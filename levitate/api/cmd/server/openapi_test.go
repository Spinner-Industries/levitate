package main

import (
	"context"
	"net/http"
	"os"
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.yaml.in/yaml/v3"
)

// specPath is the API reference, relative to this package.
const specPath = "../../openapi.yaml"

// TestOpenAPIMatchesRouter keeps openapi.yaml in step with the router main
// serves. It fails when a route is missing from the spec, when the spec lists
// a route the router does not have, when an operation's security or
// x-staging-only does not match how the route is registered, or when the spec
// is inconsistent with itself. Change a route and openapi.yaml together.
func TestOpenAPIMatchesRouter(t *testing.T) {
	production := walkRoutes(t, false)
	staging := walkRoutes(t, true)
	for key := range production {
		if _, ok := staging[key]; !ok {
			t.Fatalf("%s is registered without staging but not with it", key)
		}
	}

	spec := loadSpec(t)

	var missing, extra []string
	for key := range staging {
		if _, ok := spec.operations[key]; !ok {
			missing = append(missing, key)
		}
	}
	for key := range spec.operations {
		if _, ok := staging[key]; !ok {
			extra = append(extra, key)
		}
	}
	sort.Strings(missing)
	sort.Strings(extra)
	for _, key := range missing {
		t.Errorf("route %s is not in openapi.yaml: document it", key)
	}
	for _, key := range extra {
		t.Errorf("openapi.yaml lists %s, which the router does not serve: remove it", key)
	}

	for key, auth := range staging {
		op, ok := spec.operations[key]
		if !ok {
			continue
		}
		if got := op.auth(); got != auth {
			t.Errorf("%s: openapi.yaml says auth %q, the router registers it as %q", key, got, auth)
		}
		_, inProduction := production[key]
		if op.StagingOnly == inProduction {
			t.Errorf("%s: x-staging-only is %t, but the route is registered without staging: %t", key, op.StagingOnly, inProduction)
		}
	}
	t.Logf("%d routes checked (%d outside staging)", len(staging), len(production))
}

// TestOpenAPIIsConsistent checks what a renderer would trip on: unique
// operation ids, a declared parameter for every path variable, and every
// local $ref resolving.
func TestOpenAPIIsConsistent(t *testing.T) {
	spec := loadSpec(t)
	seen := map[string]string{}
	for key, op := range spec.operations {
		if op.OperationID == "" {
			t.Errorf("%s has no operationId", key)
		} else if other, dup := seen[op.OperationID]; dup {
			t.Errorf("operationId %q is used by %s and %s", op.OperationID, key, other)
		}
		seen[op.OperationID] = key
		path := key[strings.Index(key, " ")+1:]
		for _, m := range pathVariable.FindAllStringSubmatch(path, -1) {
			if !slices.Contains(op.pathParams, m[1]) {
				t.Errorf("%s does not declare path parameter %q", key, m[1])
			}
		}
		for _, name := range op.pathParams {
			if !strings.Contains(path, "{"+name+"}") {
				t.Errorf("%s declares path parameter %q, which is not in its path", key, name)
			}
		}
	}
	for _, ref := range spec.refs {
		if !spec.resolves(ref) {
			t.Errorf("$ref %s does not resolve", ref)
		}
	}
}

var pathVariable = regexp.MustCompile(`\{([^}]+)\}`)

// walkRoutes builds the router main serves and returns its routes, keyed
// "METHOD /path", with the auth each one's middleware enforces. With staging
// on, the staging-only routes are registered too.
func walkRoutes(t *testing.T, staging bool) map[string]string {
	t.Helper()
	for _, key := range []string{"APP_ENV", "QA_LOGIN_ENABLED", "QA_LOGIN_SECRET", "STAGING_DEBUG_SECRET", "TOGETHER_QA_BOT_USER"} {
		t.Setenv(key, "")
		os.Unsetenv(key)
	}
	if staging {
		t.Setenv("APP_ENV", "staging")
		t.Setenv("QA_LOGIN_ENABLED", "true")
		t.Setenv("QA_LOGIN_SECRET", strings.Repeat("q", 48))
		t.Setenv("STAGING_DEBUG_SECRET", strings.Repeat("d", 48))
	}
	t.Setenv("APP_CONFIG_MIN_SUPPORTED_VERSION", "1.0.0")
	t.Setenv("APP_CONFIG_LATEST_VERSION", "1.0.0")
	t.Setenv("APP_CONFIG_APP_STORE_URL", "https://apps.apple.com/app/id0")

	// The pool connects lazily, and building the router makes no query, so
	// no database is needed.
	pool, err := pgxpool.New(context.Background(), "postgres://test:test@127.0.0.1:1/test?sslmode=disable")
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	t.Cleanup(pool.Close)
	srv := newServer(pool, serverConfig{jwtSecret: []byte("openapi-test-secret")})

	routes := map[string]string{}
	err = chi.Walk(srv.router.(chi.Routes), func(method, route string, _ http.Handler, middlewares ...func(http.Handler) http.Handler) error {
		routes[method+" "+route] = routeAuth(middlewares)
		return nil
	})
	if err != nil {
		t.Fatalf("walk: %v", err)
	}
	return routes
}

// routeAuth names the auth a route's middleware chain enforces, by the
// middleware functions' names:
//   - admin:   RequiresRole (always behind a session-only check)
//   - session: a JWT only, no personal access token
//   - bearer:  Authenticates, a JWT or a personal access token
//   - public:  none of them
func routeAuth(middlewares []func(http.Handler) http.Handler) string {
	var names []string
	for _, mw := range middlewares {
		names = append(names, runtime.FuncForPC(reflect.ValueOf(mw).Pointer()).Name())
	}
	chain := strings.Join(names, " ")
	switch {
	case strings.Contains(chain, "RequiresRole"):
		return "admin"
	case strings.Contains(chain, "RejectsAccessTokens"),
		strings.Contains(chain, "JWTAuthWithConfig") && !strings.Contains(chain, "Authenticates"):
		return "session"
	case strings.Contains(chain, "Authenticates"):
		return "bearer"
	default:
		return "public"
	}
}

type specOperation struct {
	OperationID string                 `yaml:"operationId"`
	Security    *[]map[string][]string `yaml:"security"`
	Role        string                 `yaml:"x-role"`
	StagingOnly bool                   `yaml:"x-staging-only"`
	Parameters  []struct {
		Name string `yaml:"name"`
		In   string `yaml:"in"`
	} `yaml:"parameters"`
	pathParams []string
}

// auth names the operation's auth the way routeAuth does. An operation
// without its own security inherits the document's default, bearer.
func (op specOperation) auth() string {
	if op.Security == nil {
		return "bearer"
	}
	if len(*op.Security) == 0 {
		return "public"
	}
	var schemes []string
	for _, requirement := range *op.Security {
		for scheme := range requirement {
			schemes = append(schemes, scheme)
		}
	}
	sort.Strings(schemes)
	switch {
	case slices.Equal(schemes, []string{"session"}) && op.Role == "admin":
		return "admin"
	case slices.Equal(schemes, []string{"session"}) && op.Role == "":
		return "session"
	case slices.Equal(schemes, []string{"bearer"}) && op.Role == "":
		return "bearer"
	default:
		return "unknown security " + strings.Join(schemes, ",") + " role " + op.Role
	}
}

type spec struct {
	operations map[string]specOperation
	refs       []string
	root       *yaml.Node
}

var httpMethods = map[string]bool{"get": true, "put": true, "post": true, "delete": true, "options": true, "head": true, "patch": true, "trace": true}

func loadSpec(t *testing.T) spec {
	t.Helper()
	data, err := os.ReadFile(specPath)
	if err != nil {
		t.Fatalf("read %s: %v", specPath, err)
	}
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		t.Fatalf("parse %s: %v", specPath, err)
	}
	var doc struct {
		Paths map[string]map[string]yaml.Node `yaml:"paths"`
	}
	if err := root.Decode(&doc); err != nil {
		t.Fatalf("decode %s: %v", specPath, err)
	}
	s := spec{operations: map[string]specOperation{}, root: &root}
	for path, item := range doc.Paths {
		var shared []string
		if node, ok := item["parameters"]; ok {
			var params []struct{ Name, In string }
			if err := node.Decode(&params); err != nil {
				t.Fatalf("%s parameters: %v", path, err)
			}
			for _, p := range params {
				if p.In == "path" {
					shared = append(shared, p.Name)
				}
			}
		}
		for method, node := range item {
			if !httpMethods[method] {
				continue
			}
			var op specOperation
			if err := node.Decode(&op); err != nil {
				t.Fatalf("%s %s: %v", method, path, err)
			}
			op.pathParams = slices.Clone(shared)
			for _, p := range op.Parameters {
				if p.In == "path" && !slices.Contains(op.pathParams, p.Name) {
					op.pathParams = append(op.pathParams, p.Name)
				}
			}
			s.operations[strings.ToUpper(method)+" "+path] = op
		}
	}
	collectRefs(&root, &s.refs)
	return s
}

func collectRefs(n *yaml.Node, refs *[]string) {
	if n.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(n.Content); i += 2 {
			if n.Content[i].Value == "$ref" && n.Content[i+1].Kind == yaml.ScalarNode {
				*refs = append(*refs, n.Content[i+1].Value)
			}
		}
	}
	for _, c := range n.Content {
		collectRefs(c, refs)
	}
}

// resolves reports whether a local "#/a/b/c" reference names a node.
func (s spec) resolves(ref string) bool {
	pointer, ok := strings.CutPrefix(ref, "#/")
	if !ok {
		return false
	}
	node := s.root
	if node.Kind == yaml.DocumentNode {
		node = node.Content[0]
	}
	for _, part := range strings.Split(pointer, "/") {
		part = strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")
		if node.Kind != yaml.MappingNode {
			return false
		}
		var next *yaml.Node
		for i := 0; i+1 < len(node.Content); i += 2 {
			if node.Content[i].Value == part {
				next = node.Content[i+1]
				break
			}
		}
		if next == nil {
			return false
		}
		node = next
	}
	return true
}
