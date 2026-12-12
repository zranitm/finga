// How the web client calls a message and how its route answers it are one fact: a request the route never answers waits for its timeout, and a reply the client doesn't expect is dropped.

package rules_test

import (
	"go/ast"
	"go/token"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// answersOf reads each route's answer style from its policy in the handlers' source: Handle(r, "Name", fn, command(limit, transport.Responds, …)).
func answersOf(files []*ast.File) map[string]string {
	out := map[string]string{}
	for _, f := range files {
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) != 4 {
				return true
			}
			if sel, ok := call.Fun.(*ast.SelectorExpr); !ok || sel.Sel.Name != "Handle" {
				if id, ok := call.Fun.(*ast.Ident); !ok || id.Name != "Handle" {
					return true
				}
			}
			lit, ok := call.Args[1].(*ast.BasicLit)
			policy, isCall := call.Args[3].(*ast.CallExpr)
			if !ok || lit.Kind != token.STRING || !isCall {
				return true
			}
			name, err := strconv.Unquote(lit.Value)
			if err != nil {
				return true
			}
			out[name] = "" // Hello and Ping have no answer style of their own
			if len(policy.Args) >= 2 {
				switch a := policy.Args[1].(type) {
				case *ast.SelectorExpr:
					out[name] = a.Sel.Name
				case *ast.Ident:
					out[name] = a.Name
				}
			}
			return true
		})
	}
	return out
}

// namesIn is the quoted names between start and the next stop in the client's source, lower-camel as the client writes them.
func namesIn(src, start, stop string) []string {
	i := strings.Index(src, start)
	if i < 0 {
		return nil
	}
	rest := src[i+len(start):]
	end := strings.Index(rest, stop)
	if end < 0 {
		return nil
	}
	var out []string
	for _, m := range regexp.MustCompile(`'(\w+)'`).FindAllStringSubmatch(rest[:end], -1) {
		out = append(out, m[1])
	}
	slices.Sort(out)
	return out
}

// lowerFirst is a message name as the client spells it: InventoryMove, inventoryMove.
func lowerFirst(name string) string { return strings.ToLower(name[:1]) + name[1:] }

// answered are the routes whose answer style is one of styles, as the client names them.
func answered(answers map[string]string, styles ...string) []string {
	var out []string
	for name, style := range answers {
		if slices.Contains(styles, style) {
			out = append(out, lowerFirst(name))
		}
	}
	slices.Sort(out)
	return out
}

// answerDrift lists where the client's three ways to send a message differ from the answers the routes give: request() for those that answer with a response, send() for the one that answers only a failure, sendAction() and sendInput() for those that answer none.
func answerDrift(answers map[string]string, socket string) []string {
	var out []string
	check := func(way string, client, server []string) {
		for _, n := range client {
			if !slices.Contains(server, n) {
				out = append(out, way+" sends "+n+", whose route answers otherwise")
			}
		}
		for _, n := range server {
			if !slices.Contains(client, n) {
				out = append(out, "the client has no "+way+" for "+n)
			}
		}
	}
	check("request()", namesIn(socket, "type RequestType =", ";"), answered(answers, "Responds"))
	sends := slices.DeleteFunc(namesIn(socket, "send<T extends", ">"), func(n string) bool { return n == "ping" })
	check("send()", sends, answered(answers, "RespondsOnError"))
	actions := append(namesIn(socket, "type ActionType =", ";"), "input") // sendInput is the keys' own call
	slices.Sort(actions)
	check("sendAction()/sendInput()", actions, answered(answers, "Logs"))
	return out
}

// A route that answers and a client that doesn't wait for it, or the reverse, is found by the player's first try: so it is found here.
func TestTheClientCallsEachMessageAsItsRouteAnswers(t *testing.T) {
	socket, err := os.ReadFile("../../../web/src/net/socket.ts")
	if err != nil {
		t.Fatal(err)
	}
	answers := answersOf(goFiles(t, handlerDirs(t)...))
	if len(answers) == 0 {
		t.Fatal("found no route")
	}
	for _, drift := range answerDrift(answers, string(socket)) {
		t.Error(drift)
	}
}

// The check finds each way the two sides can differ, and none in an agreeing pair.
func TestTheAnswerCheckFindsEachDrift(t *testing.T) {
	socket := `type RequestType =
  | 'inventoryMove'
  | 'equip';
type ActionType = 'attack';
  send<T extends 'chatSend' | 'ping'>(t: T) {}`
	agreeing := map[string]string{
		"InventoryMove": "Responds", "Equip": "Responds", "ChatSend": "RespondsOnError",
		"Attack": "Logs", "Input": "Logs", "Ping": "", "Hello": "",
	}
	if got := answerDrift(agreeing, socket); len(got) != 0 {
		t.Fatalf("an agreeing pair has drift: %v", got)
	}
	for name, change := range map[string]func(map[string]string){
		"a response the client doesn't wait for": func(a map[string]string) { a["Teleport"] = "Responds" },
		"a request the route doesn't answer":     func(a map[string]string) { a["Equip"] = "Logs" },
		"a failure reply the client drops":       func(a map[string]string) { a["Teleport"] = "RespondsOnError" },
		"a send the route answers with a reply":  func(a map[string]string) { a["ChatSend"] = "Responds" },
		"an action that now answers":             func(a map[string]string) { a["Attack"] = "Responds" },
	} {
		a := map[string]string{}
		for k, v := range agreeing {
			a[k] = v
		}
		change(a)
		if len(answerDrift(a, socket)) == 0 {
			t.Errorf("%s was not found", name)
		}
	}
}
