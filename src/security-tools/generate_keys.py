#!/usr/bin/env python3
"""
Generates a real RS256 (RSA) key pair for the auth server to sign and
verify JWTs with.

Run this ONCE before `docker compose up` (the private/public key files are
bind-mounted read-only into the auth-server container). Re-running it will
refuse to overwrite an existing key pair unless --force is passed, since
rotating keys invalidates every previously issued token.
"""
import argparse
import os
import subprocess
import sys

KEY_SIZE_BITS = 2048


def generate_keys(output_dir: str, force: bool = False) -> None:
    os.makedirs(output_dir, exist_ok=True)

    private_path = os.path.join(output_dir, "private.pem")
    public_path = os.path.join(output_dir, "public.pem")

    if not force and (os.path.exists(private_path) or os.path.exists(public_path)):
        print(f"[SKIP] Key pair already exists in {output_dir}. "
              f"Use --force to regenerate (this invalidates all issued tokens).")
        return

    print("[SYSTEM INFO] Generating RS256 (RSA-2048) key pair...")

    subprocess.run(
        ["openssl", "genpkey", "-algorithm", "RSA", "-out", private_path,
         "-pkeyopt", f"rsa_keygen_bits:{KEY_SIZE_BITS}"],
        check=True,
    )
    subprocess.run(
        ["openssl", "rsa", "-pubout", "-in", private_path, "-out", public_path],
        check=True,
    )

    os.chmod(private_path, 0o600)
    os.chmod(public_path, 0o644)

    print(f"[SECURITY BOUNDARY] Private key written to: {private_path} (mode 600)")
    print(f"[SECURITY BOUNDARY] Public key written to:  {public_path}")
    print("[SYSTEM INFO] Key generation complete. These files are already "
          "covered by .gitignore -- do not commit them.")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--output-dir",
        default=os.path.join(os.path.dirname(__file__), "secure-storage"),
        help="Directory to write private.pem / public.pem into.",
    )
    parser.add_argument(
        "--force",
        action="store_true",
        help="Overwrite an existing key pair (invalidates issued tokens).",
    )
    args = parser.parse_args()

    try:
        generate_keys(args.output_dir, force=args.force)
    except FileNotFoundError:
        print("[FATAL] openssl was not found on PATH. Install openssl and re-run.",
              file=sys.stderr)
        sys.exit(1)
    except subprocess.CalledProcessError as exc:
        print(f"[FATAL] openssl exited with code {exc.returncode}.", file=sys.stderr)
        sys.exit(1)
