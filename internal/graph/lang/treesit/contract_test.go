package treesit

import (
	"strings"
	"testing"
)

func contracts(t *testing.T, rel, src string) string {
	t.Helper()
	f, err := Scan(rel, []byte(src))
	if err != nil {
		t.Fatalf("%s refused: %v", rel, err)
	}
	var out []string
	for _, c := range f.Contracts {
		s := string(c.Pred) + " " + c.Kind + " "
		if c.Method != "" {
			s += c.Method + " "
		}
		s += c.Name
		if c.Base != "" {
			s += " from " + c.Base
		}
		out = append(out, s)
	}
	return strings.Join(out, "; ")
}

// TestScan_Contracts: a route a file serves, a request it sends, a table a
// SQL string of it names and an event it publishes or takes are contracts,
// read from the literal at a call or an annotation whose shape says which.
func TestScan_Contracts(t *testing.T) {
	for _, c := range []struct{ rel, src, want string }{
		{"a.ts", `app.get("/users/:id", h)`, "exposes http GET /users/:id"},
		{"a.ts", "router.post(`/users/${u.id}/x`, h)", "exposes http POST /users/{id}/x"},
		{"a.ts", `@Controller("cats") class C { @Get(":id") find() {} @Post() add() {} }`, "exposes http GET /cats/:id; exposes http POST /cats"},
		{"a.ts", "fetch(`${process.env.AUTH_URL}/sessions?x=1`, { method: 'POST' })", "consumes http POST /sessions from AUTH_URL"},
		{"a.ts", `axios.get(AUTH_URL + "/sessions/" + id)`, "consumes http GET /sessions/{} from AUTH_URL"},
		{"a.ts", `fetch("https://auth.internal/v1/x")`, "consumes http GET /v1/x from auth.internal"},
		{"a.ts", `bus.publish("order.created", o); bus.subscribe("order.created", f)`, "publishes event order.created; subscribes event order.created"},
		{"a.ts", `db.query("SELECT a FROM users u JOIN orders o ON 1=1"); db.query("DELETE FROM carts")`,
			"reads table users; reads table orders; writes table carts"},
		{"a.py", "@app.get(\"/u/{id}\")\ndef a(id): pass\n", "exposes http GET /u/{id}"},
		{"a.py", "@bp.route('/u', methods=['POST', 'PUT'])\ndef a(): pass\n", "exposes http POST /u; exposes http PUT /u"},
		{"a.py", "requests.post(f\"{AUTH_URL}/u/{x['id']}\")\n", "consumes http POST /u/{} from AUTH_URL"},
		{"A.java", `@RequestMapping("/api") class A { @GetMapping("/x") void a() {} @PostMapping(value = "/y") void b() {} @KafkaListener(topics = "orders") void c() {} }`,
			"exposes http GET /api/x; exposes http POST /api/y; subscribes event orders"},
		{"a.rs", "#[get(\"/x\")]\nasync fn a() {}\nfn r() { Router::new().route(\"/y\", get(a).post(b)) }\n",
			"exposes http GET /x; exposes http GET /y; exposes http POST /y"},
		{"a.php", "<?php Route::get('/x/{id}', [A::class, 'b']); Http::post(\"$base/y\");", "exposes http GET /x/{id}; consumes http POST /y from base"},
		{"a.rb", "get '/x' do\nend\npost 'u/:id', to: 'u#p'\nHTTParty.get(\"#{AUTH}/z\")\n",
			"exposes http GET /x; exposes http POST /u/:id; consumes http GET /z from AUTH"},
		{"a.cpp", `void f() { db.exec("INSERT INTO users VALUES (1)"); }`, "writes table users"},
	} {
		if got := contracts(t, c.rel, c.src); got != c.want {
			t.Errorf("%s: %s\n got %q\nwant %q", c.rel, c.src, got, c.want)
		}
	}
}

// TestScan_NoContractFromAGuess: a call whose receiver says neither server
// nor client, a DOM event, a route in a comment, and a string that is no
// path are no contract.
func TestScan_NoContractFromAGuess(t *testing.T) {
	for _, c := range []struct{ rel, src string }{
		{"a.ts", `cache.get("/users"); map.delete("/x")`},
		{"a.ts", `el.on("click", f); el.emit("change")`},
		{"a.ts", `// app.get("/users", h)`},
		{"a.ts", `app.get("title")`},
		{"a.ts", `fetch(url); fetch("data.json")`},
		{"a.ts", `log("select a FROM users"); log("SELECT a plan FROM the list")`},
		{"a.rb", `get "/users"`},
		{"a.ts", `bus.publish("a sentence, not a topic")`},
	} {
		if got := contracts(t, c.rel, c.src); got != "" {
			t.Errorf("%s: %s: %q, want none", c.rel, c.src, got)
		}
	}
}
