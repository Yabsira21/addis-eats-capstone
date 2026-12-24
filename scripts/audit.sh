#!/usr/bin/env bash
set -euo pipefail

echo "=== Addis Eats Security & Coherence Audit ==="

echo "[1] Checking for DEV_AUTH_BYPASS leftovers..."
! grep -rn "DEV_AUTH_BYPASS\|X-User-ID" cmd internal || { echo "FAIL: dev bypass left in code"; exit 1; }

echo "[2] Checking for hardcoded localhost/8080/http:// outside tests..."
! grep -rn "localhost\|:8080\|http://" cmd internal --exclude="*_test.go" || { echo "WARN: review matches above"; }

echo "[3] Checking for wildcard CORS..."
! grep -rn 'Access-Control-Allow-Origin.*\*' cmd internal || { echo "FAIL: wildcard CORS found"; exit 1; }

echo "[4] Checking for committed secrets / JWT literals..."
! grep -rnE "BEGIN (RSA|EC|PRIVATE) KEY|sk-[A-Za-z0-9]{20,}|eyJ[A-Za-z0-9_-]{10,}\." cmd internal || { echo "FAIL: potential secret found"; exit 1; }

echo "[5] Checking JWT algorithm pinning..."
grep -rn "WithValidMethods" internal/auth || { echo "FAIL: JWT algorithm not pinned"; exit 1; }

echo "[6] Checking MaxBytesReader presence..."
grep -rn "MaxBytesReader" cmd/api || { echo "FAIL: MaxBytesReader missing"; exit 1; }

echo "[7] Checking DisallowUnknownFields presence..."
grep -rn "DisallowUnknownFields" cmd/api || { echo "FAIL: DisallowUnknownFields missing"; exit 1; }

echo "[8] Checking security headers..."
grep -rn "nosniff" cmd/api >/dev/null
grep -rn "DENY" cmd/api >/dev/null
grep -rn "Vary" cmd/api >/dev/null

echo "[9] Checking PathValue vs policy calls..."
echo "  PathValue refs: $(grep -rn 'PathValue' cmd/api | grep -v _test.go | wc -l)"
echo "  Policy refs:    $(grep -rn 'app\.can' cmd/api | grep -v _test.go | wc -l)"

echo "=== Audit complete ==="
