package main

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"math/big"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

var (
	signingKey *rsa.PrivateKey
	kid        string
)

func keyPath() string {
	if p := os.Getenv("KEY_PATH"); p != "" {
		return p
	}
	return "/data/mock-auth-key.pem"
}

func loadOrGenerateKey() (*rsa.PrivateKey, error) {
	path := keyPath()
	data, err := os.ReadFile(path)
	if err == nil {
		block, _ := pem.Decode(data)
		if block != nil {
			key, err := x509.ParsePKCS1PrivateKey(block.Bytes)
			if err == nil {
				return key, nil
			}
		}
	}

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, err
	}

	block := &pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: x509.MarshalPKCS1PrivateKey(key),
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	if err := os.WriteFile(path, pem.EncodeToMemory(block), 0600); err != nil {
		return nil, err
	}
	return key, nil
}

func init() {
	var err error
	signingKey, err = loadOrGenerateKey()
	if err != nil {
		panic(err)
	}
	h := sha256.New()
	h.Write(signingKey.PublicKey.N.Bytes())
	kid = base64.RawURLEncoding.EncodeToString(h.Sum(nil))[:16]
}

type jwk struct {
	Kty string `json:"kty"`
	Use string `json:"use"`
	Kid string `json:"kid"`
	N   string `json:"n"`
	E   string `json:"e"`
}

type jwksResponse struct {
	Keys []jwk `json:"keys"`
}

func jwksHandler(w http.ResponseWriter, r *http.Request) {
	resp := jwksResponse{
		Keys: []jwk{{
			Kty: "RSA",
			Use: "sig",
			Kid: kid,
			N:   base64.RawURLEncoding.EncodeToString(signingKey.PublicKey.N.Bytes()),
			E:   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(signingKey.PublicKey.E)).Bytes()),
		}},
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

// signToken creates a signed JWT for the given subject and claims.
func signToken(sub string, tenantID string, roles, permissions []string, attributes map[string]string) (string, error) {
	now := time.Now()
	claims := jwt.MapClaims{
		"iss":         "http://mock-auth:8080",
		"sub":         sub,
		"aud":         "plantx-portal",
		"exp":         now.Add(time.Hour).Unix(),
		"iat":         now.Unix(),
		"tenant_id":   tenantID,
		"roles":       roles,
		"permissions": permissions,
	}
	for k, v := range attributes {
		claims[k] = v
	}
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	token.Header["kid"] = kid
	return token.SignedString(signingKey)
}

func iamURL() string {
	if u := os.Getenv("IAM_URL"); u != "" {
		return strings.TrimRight(u, "/")
	}
	return "http://iam-service:8081"
}

type iamUser struct {
	ID       string   `json:"id"`
	Username string   `json:"username"`
	RoleIDs  []string `json:"roleIds"`
}

type iamRole struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Permissions []string `json:"permissions"`
}

type iamPermission struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// fetchIAMUserAccess loads the role names and effective permission names for a user from IAM.
// It uses a service admin token so it can read users/roles/permissions.
func fetchIAMUserAccess(username string) (roles []string, permissions []string, err error) {
	base := iamURL()
	if base == "" {
		return nil, nil, fmt.Errorf("IAM_URL not configured")
	}

	adminToken, err := signToken("admin", "platform", []string{"admin"}, adminPermissions(), map[string]string{"department": "platform"})
	if err != nil {
		return nil, nil, err
	}

	client := &http.Client{Timeout: 5 * time.Second}
	authHeader := "Bearer " + adminToken

	// Find user by username.
	usersReq, err := http.NewRequest("GET", base+"/api/iam/v1/users", nil)
	if err != nil {
		return nil, nil, err
	}
	usersReq.Header.Set("Authorization", authHeader)
	usersResp, err := client.Do(usersReq)
	if err != nil {
		return nil, nil, err
	}
	var usersWrap struct {
		Users []iamUser `json:"users"`
	}
	if err := json.NewDecoder(usersResp.Body).Decode(&usersWrap); err != nil {
		usersResp.Body.Close()
		return nil, nil, err
	}
	usersResp.Body.Close()

	var target *iamUser
	for i := range usersWrap.Users {
		if usersWrap.Users[i].Username == username {
			target = &usersWrap.Users[i]
			break
		}
	}
	if target == nil {
		return nil, nil, fmt.Errorf("user %q not found in IAM", username)
	}

	// Load roles.
	rolesReq, err := http.NewRequest("GET", base+"/api/iam/v1/roles", nil)
	if err != nil {
		return nil, nil, err
	}
	rolesReq.Header.Set("Authorization", authHeader)
	rolesResp, err := client.Do(rolesReq)
	if err != nil {
		return nil, nil, err
	}
	var rolesWrap struct {
		Roles []iamRole `json:"roles"`
	}
	if err := json.NewDecoder(rolesResp.Body).Decode(&rolesWrap); err != nil {
		rolesResp.Body.Close()
		return nil, nil, err
	}
	rolesResp.Body.Close()

	roleNames := make(map[string]string)
	rolePerms := make(map[string][]string)
	for _, r := range rolesWrap.Roles {
		roleNames[r.ID] = r.Name
		rolePerms[r.Name] = r.Permissions
	}

	// Load permission id -> name mapping.
	permsReq, err := http.NewRequest("GET", base+"/api/iam/v1/permissions", nil)
	if err != nil {
		return nil, nil, err
	}
	permsReq.Header.Set("Authorization", authHeader)
	permsResp, err := client.Do(permsReq)
	if err != nil {
		return nil, nil, err
	}
	var permsWrap struct {
		Permissions []iamPermission `json:"permissions"`
	}
	if err := json.NewDecoder(permsResp.Body).Decode(&permsWrap); err != nil {
		permsResp.Body.Close()
		return nil, nil, err
	}
	permsResp.Body.Close()

	permNames := make(map[string]string)
	for _, p := range permsWrap.Permissions {
		permNames[p.ID] = p.Name
	}

	var roleResult []string
	seen := make(map[string]struct{})
	var result []string
	for _, roleID := range target.RoleIDs {
		roleName := roleNames[roleID]
		if roleName == "" {
			roleName = roleID
		}
		roleResult = append(roleResult, roleName)
		for _, permID := range rolePerms[roleName] {
			if _, ok := seen[permID]; ok {
				continue
			}
			seen[permID] = struct{}{}
			if name := permNames[permID]; name != "" {
				result = append(result, name)
			}
		}
	}
	return roleResult, result, nil
}

func adminPermissions() []string {
	return []string{
		"platform:admin",
		"tenant:create", "tenant:read", "tenant:list",
		"iam:create", "iam:read", "iam:list",
		"gateway:create", "gateway:read", "gateway:list",
		"audit:read", "audit:list",
		"service:list", "service:read", "service:delete",
		"microapp:create", "microapp:list", "microapp:update", "microapp:delete",
		"menu:create", "menu:list", "menu:update", "menu:delete",
		"permission:create", "permission:list", "permission:delete",
		"role:create", "role:read", "role:update", "role:delete",
		"route:read", "route:update", "route:sync",
		"registry:read",
	}
}

func tokenHandler(w http.ResponseWriter, r *http.Request) {
	username := r.FormValue("username")
	if username == "" {
		username = "demo"
	}

	var tenantID string
	var roles []string
	var permissions []string
	var attributes map[string]string

	switch username {
	case "admin":
		tenantID = "platform"
		attributes = map[string]string{"department": "platform"}
	default:
		tenantID = "t_001"
		if strings.HasSuffix(username, "-b") {
			tenantID = "t_002"
		}
		attributes = map[string]string{"department": "sales"}
	}

	roles = defaultRolesFor(username)
	permissions = defaultPermissionsFor(username)
	if iamRoles, iamPerms, err := fetchIAMUserAccess(username); err == nil {
		if len(iamRoles) > 0 {
			roles = iamRoles
		}
		if len(iamPerms) > 0 {
			permissions = iamPerms
		}
	} else {
		fmt.Fprintf(os.Stderr, "mock-auth: failed to fetch IAM access for %s: %v\n", username, err)
	}

	signed, err := signToken(username, tenantID, roles, permissions, attributes)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"access_token": signed,
		"token_type":   "Bearer",
		"expires_in":   3600,
	})
}

func defaultRolesFor(username string) []string {
	if username == "admin" {
		return []string{"admin"}
	}
	return []string{"user"}
}

func defaultPermissionsFor(username string) []string {
	if username == "admin" {
		return adminPermissions()
	}
	return []string{"order:create", "order:read", "order:list"}
}

func main() {
	http.HandleFunc("/.well-known/jwks.json", jwksHandler)
	http.HandleFunc("/oauth/token", tokenHandler)
	fmt.Println("mock auth server on :8080")
	if err := http.ListenAndServe(":8080", nil); err != nil {
		panic(err)
	}
}
