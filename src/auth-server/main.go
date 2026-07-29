package main

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"database/sql"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	_ "github.com/lib/pq" // PostgreSQL driver
	"golang.org/x/crypto/bcrypt"
)

var (
	db         *sql.DB
	privateKey *rsa.PrivateKey
	publicKey  *rsa.PublicKey
	tokenTTL   time.Duration
)

// AuthClaims is what gets encoded into every JWT this server issues, and
// what gets read back out during /v1/validate.
type AuthClaims struct {
	UserID      int      `json:"user_id"`
	Username    string   `json:"username"`
	Roles       []string `json:"roles"`
	Permissions []string `json:"permissions"`
	jwt.RegisteredClaims
}

// withCORS lets a static demo page (opened directly from disk, or served
// from any origin) call this API from the browser during a live showcase,
// without needing another container or reverse proxy.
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

func writeJSON(w http.ResponseWriter, status int, payload interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		log.Printf("failed to encode JSON response: %v", err)
	}
}

func loadPrivateKey(path string) (*rsa.PrivateKey, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading private key file: %w", err)
	}
	block, _ := pem.Decode(raw)
	if block == nil {
		return nil, errors.New("no PEM block found in private key file")
	}

	if key, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return key, nil
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("parsing private key (tried PKCS1 and PKCS8): %w", err)
	}
	rsaKey, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("private key is not an RSA key")
	}
	return rsaKey, nil
}

// loadOrGenerateKey returns the RSA key at path, or -- if the file is missing
// or unreadable -- generates an ephemeral in-memory key so the server always
// boots. A persistent key (see security-tools/generate_keys.py) is preferred
// in real use, because an ephemeral key invalidates every previously issued
// token whenever the container restarts.
func loadOrGenerateKey(path string) (*rsa.PrivateKey, error) {
	key, err := loadPrivateKey(path)
	if err == nil {
		log.Printf("Loaded RS256 private key from %s", path)
		return key, nil
	}
	log.Printf("WARNING: could not load private key from %s (%v).", path, err)
	log.Printf("WARNING: generating an EPHEMERAL in-memory RS256 key so the server can start. " +
		"Tokens are invalidated whenever this container restarts. " +
		"Run security-tools/generate_keys.py to provision a persistent key.")
	generated, gerr := rsa.GenerateKey(rand.Reader, 2048)
	if gerr != nil {
		return nil, fmt.Errorf("generating fallback key: %w", gerr)
	}
	return generated, nil
}

func buildDSN() string {
	host := os.Getenv("DB_HOST")
	port := os.Getenv("DB_PORT")
	user := os.Getenv("DB_USER")
	password := os.Getenv("DB_PASSWORD")
	name := os.Getenv("DB_NAME")
	sslmode := os.Getenv("DB_SSLMODE")
	if sslmode == "" {
		sslmode = "disable"
	}
	return fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=%s",
		host, port, user, password, name, sslmode)
}

// fetchRolesAndPermissions looks up every role bound to a user, and every
// permission granted by those roles. This is the piece that was entirely
// missing before: nothing previously connected an authenticated user back
// to the RBAC tables at all.
func fetchRolesAndPermissions(userID int) ([]string, []string, error) {
	roleRows, err := db.Query(`
		SELECT tr.name
		FROM target_roles tr
		JOIN user_role_bindings urb ON urb.role_id = tr.id
		WHERE urb.user_id = $1`, userID)
	if err != nil {
		return nil, nil, fmt.Errorf("querying roles: %w", err)
	}
	defer roleRows.Close()

	var roles []string
	for roleRows.Next() {
		var name string
		if err := roleRows.Scan(&name); err != nil {
			return nil, nil, fmt.Errorf("scanning role row: %w", err)
		}
		roles = append(roles, name)
	}

	permRows, err := db.Query(`
		SELECT DISTINCT sp.slug
		FROM system_permissions sp
		JOIN role_permission_bindings rpb ON rpb.permission_id = sp.id
		JOIN user_role_bindings urb ON urb.role_id = rpb.role_id
		WHERE urb.user_id = $1`, userID)
	if err != nil {
		return nil, nil, fmt.Errorf("querying permissions: %w", err)
	}
	defer permRows.Close()

	var perms []string
	for permRows.Next() {
		var slug string
		if err := permRows.Scan(&slug); err != nil {
			return nil, nil, fmt.Errorf("scanning permission row: %w", err)
		}
		perms = append(perms, slug)
	}

	return roles, perms, nil
}

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func loginHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	var req loginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if req.Username == "" || req.Password == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "username and password are required"})
		return
	}

	var userID int
	var passwordHash string
	err := db.QueryRow(`SELECT id, password_hash FROM users WHERE username = $1`, req.Username).
		Scan(&userID, &passwordHash)
	if err == sql.ErrNoRows {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid credentials"})
		return
	} else if err != nil {
		log.Printf("db error during login: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(req.Password)); err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid credentials"})
		return
	}

	roles, perms, err := fetchRolesAndPermissions(userID)
	if err != nil {
		log.Printf("error fetching roles/permissions: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}

	now := time.Now()
	claims := AuthClaims{
		UserID:      userID,
		Username:    req.Username,
		Roles:       roles,
		Permissions: perms,
		RegisteredClaims: jwt.RegisteredClaims{
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(tokenTTL)),
			Issuer:    "centralized-rbac-server/auth-server",
			Subject:   strconv.Itoa(userID),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	signed, err := token.SignedString(privateKey)
	if err != nil {
		log.Printf("error signing token: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}

	log.Printf("[AUDIT] login granted user=%s user_id=%d roles=%v", req.Username, userID, roles)

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"token":      signed,
		"expires_in": int(tokenTTL.Seconds()),
	})
}

func validateHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	authHeader := r.Header.Get("Authorization")
	if !strings.HasPrefix(authHeader, "Bearer ") {
		writeJSON(w, http.StatusUnauthorized, map[string]string{
			"status":  "invalid",
			"message": "missing or malformed Authorization header",
		})
		return
	}
	rawToken := strings.TrimPrefix(authHeader, "Bearer ")

	claims := &AuthClaims{}
	token, err := jwt.ParseWithClaims(rawToken, claims, func(t *jwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwt.SigningMethodRSA); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Method)
		}
		return publicKey, nil
	})

	if err != nil || !token.Valid {
		log.Printf("[AUDIT] validate denied reason=%v", err)
		writeJSON(w, http.StatusUnauthorized, map[string]string{
			"status":  "invalid",
			"message": "token failed verification or is expired",
		})
		return
	}

	log.Printf("[AUDIT] validate granted user=%s user_id=%d roles=%v", claims.Username, claims.UserID, claims.Roles)

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"status": "active",
		"claims": map[string]interface{}{
			"user_id":     claims.UserID,
			"username":    claims.Username,
			"roles":       claims.Roles,
			"permissions": claims.Permissions,
			"exp":         claims.ExpiresAt.Unix(),
		},
	})
}

func healthHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	if err := db.Ping(); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "db unreachable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	var err error
	db, err = sql.Open("postgres", buildDSN())
	if err != nil {
		log.Fatalf("failed to open database connection: %v", err)
	}
	defer db.Close()
	if err := db.Ping(); err != nil {
		log.Fatalf("failed to reach database: %v", err)
	}

	keyPath := os.Getenv("PRIVATE_KEY_PATH")
	if keyPath == "" {
		keyPath = "/etc/identity/keys/private.pem"
	}
	privateKey, err = loadOrGenerateKey(keyPath)
	if err != nil {
		log.Fatalf("failed to obtain an RS256 private key: %v", err)
	}
	publicKey = &privateKey.PublicKey

	ttlSeconds, err := strconv.Atoi(os.Getenv("TOKEN_TTL_SECONDS"))
	if err != nil || ttlSeconds <= 0 {
		ttlSeconds = 3600
	}
	tokenTTL = time.Duration(ttlSeconds) * time.Second

	http.HandleFunc("/v1/login", withCORS(loginHandler))
	http.HandleFunc("/v1/validate", withCORS(validateHandler))
	http.HandleFunc("/healthz", withCORS(healthHandler))

	log.Printf("Core Authentication Engine starting on port %s (token TTL: %s)...", port, tokenTTL)
	if err := http.ListenAndServe(":"+port, nil); err != nil {
		log.Fatalf("Server startup isolation failure: %v", err)
	}
}
