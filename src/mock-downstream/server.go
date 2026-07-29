package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"time"
)

// validateResponse mirrors the JSON shape returned by the auth server's
// /v1/validate endpoint.
type validateResponse struct {
	Status string `json:"status"`
	Claims struct {
		UserID      int      `json:"user_id"`
		Username    string   `json:"username"`
		Roles       []string `json:"roles"`
		Permissions []string `json:"permissions"`
	} `json:"claims"`
}

var (
	authValidateURL    string
	requiredPermission string
	httpClient         = &http.Client{Timeout: 5 * time.Second}
)

func hasPermission(perms []string, required string) bool {
	for _, p := range perms {
		if p == required {
			return true
		}
	}
	return false
}

// checkAuthorization forwards the caller's bearer token to the centralized
// auth server and asks it whether the token is valid and what it grants.
// Previously this downstream service never made this call at all -- it
// returned "access granted" to every request unconditionally.
func checkAuthorization(authHeader string) (*validateResponse, int) {
	if authHeader == "" {
		return nil, http.StatusUnauthorized
	}

	req, err := http.NewRequest(http.MethodGet, authValidateURL, nil)
	if err != nil {
		log.Printf("failed to build validate request: %v", err)
		return nil, http.StatusInternalServerError
	}
	req.Header.Set("Authorization", authHeader)

	resp, err := httpClient.Do(req)
	if err != nil {
		log.Printf("failed to reach auth server at %s: %v", authValidateURL, err)
		return nil, http.StatusBadGateway
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, http.StatusUnauthorized
	}

	var parsed validateResponse
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		log.Printf("failed to decode auth server response: %v", err)
		return nil, http.StatusInternalServerError
	}
	if parsed.Status != "active" {
		return nil, http.StatusUnauthorized
	}

	return &parsed, http.StatusOK
}

func withCORS(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next(w, r)
	}
}

func resourceHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusMethodNotAllowed)
		json.NewEncoder(w).Encode(map[string]string{"error": "method not allowed"})
		return
	}

	authHeader := r.Header.Get("Authorization")

	claims, status := checkAuthorization(authHeader)
	if status != http.StatusOK {
		log.Printf("[AUDIT] resource access denied status=%d", status)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		json.NewEncoder(w).Encode(map[string]string{
			"error": "access denied: token missing, invalid, or expired",
		})
		return
	}

	if !hasPermission(claims.Claims.Permissions, requiredPermission) {
		log.Printf("[AUDIT] resource access denied user=%s reason=missing_permission required=%s has=%v",
			claims.Claims.Username, requiredPermission, claims.Claims.Permissions)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		json.NewEncoder(w).Encode(map[string]string{
			"error": "access denied: missing required permission " + requiredPermission,
		})
		return
	}

	log.Printf("[AUDIT] resource access granted user=%s roles=%v", claims.Claims.Username, claims.Claims.Roles)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"payload":    "Access granted to secure down-tier resource matrix.",
		"granted_to": claims.Claims.Username,
		"roles":      claims.Claims.Roles,
	})
}

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8081"
	}

	authValidateURL = os.Getenv("AUTH_SERVER_VALIDATE_URL")
	if authValidateURL == "" {
		log.Fatal("AUTH_SERVER_VALIDATE_URL must be set -- this service cannot enforce RBAC without it")
	}

	requiredPermission = os.Getenv("REQUIRED_PERMISSION")
	if requiredPermission == "" {
		requiredPermission = "identity:write"
	}

	http.HandleFunc("/resource", withCORS(resourceHandler))

	log.Printf("Mock Service Broker up on port %s, delegating auth to %s (requires permission: %s)...",
		port, authValidateURL, requiredPermission)
	if err := http.ListenAndServe(":"+port, nil); err != nil {
		log.Fatalf("Mock server execution failure: %v", err)
	}
}
