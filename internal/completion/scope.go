package completion

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const maxScopeDepth = 48

type tokenRange struct{ start, end int }

type relation struct {
	path       []Token
	alias      Token
	projection *projection
}

type projection struct {
	names []string
	stars []relation
}

type cteScope struct {
	parent *cteScope
	local  map[string]relation
}

type queryScope struct {
	sources []relation
	ctes    *cteScope
	output  *projection
}

type scopeParser struct {
	tokens       []Token
	ends         []int
	engine, text string
}

func scopeAt(text string, tokens []Token, cursor int, engine string) queryScope {
	p := scopeParser{engine: engine, text: text}
	for _, token := range tokens {
		if token.Kind != "comment" {
			p.tokens = append(p.tokens, token)
		}
	}
	p.ends = make([]int, len(p.tokens))
	var stack []int
	for i, token := range p.tokens {
		switch {
		case symbol(token, "("):
			p.ends[i] = len(p.tokens)
			stack = append(stack, i)
		case symbol(token, ")") && len(stack) > 0:
			p.ends[stack[len(stack)-1]] = i
			stack = stack[:len(stack)-1]
		}
	}
	start, end := 0, len(p.tokens)
	for i := 0; i < end; i = p.next(i, end) {
		token := p.tokens[i]
		goLine := engine == "sqlserver" && batchSeparator(text, token)
		if !symbol(token, ";") && !goLine {
			continue
		}
		if token.Start >= cursor {
			end = i
			break
		}
		start = i + 1
		if goLine && start < end && !strings.Contains(text[token.End:p.tokens[start].Start], "\n") {
			i++
			start++
		}
	}
	return p.query(tokenRange{start, end}, nil, nil, cursor, 0)
}

func symbol(t Token, value string) bool { return t.Kind == "symbol" && t.Text == value }

func keyword(t Token) string {
	if t.Kind == "identifier" && !t.Quoted {
		return strings.ToUpper(t.Text)
	}
	return ""
}

func nameToken(t Token) bool {
	if t.Kind != "identifier" || t.Text == "" || !t.Closed {
		return false
	}
	if t.Quoted {
		return true
	}
	r, _ := utf8.DecodeRuneInString(t.Text)
	return !unicode.IsDigit(r) && r != '@'
}

func nameKey(t Token, engine string) string {
	if engine == "postgres" && t.Quoted {
		return t.Text
	}
	return strings.ToLower(t.Text)
}

func resultName(t Token, engine string) string {
	if engine == "postgres" && !t.Quoted {
		return strings.ToLower(t.Text)
	}
	return t.Text
}

func (p scopeParser) next(i, end int) int {
	if symbol(p.tokens[i], "(") {
		return min(p.ends[i]+1, end)
	}
	return i + 1
}

func (p scopeParser) inside(i, end, cursor int) bool {
	close := p.ends[i]
	return cursor >= p.tokens[i].End && (close >= end || cursor <= p.tokens[close].Start)
}

func (p scopeParser) query(span tokenRange, outer []relation, inherited *cteScope, cursor, depth int) queryScope {
	if span.start >= span.end || depth == maxScopeDepth {
		return queryScope{sources: outer, ctes: inherited}
	}
	ctes := inherited
	start, end := span.start, span.end
	if keyword(p.tokens[start]) == "WITH" {
		ctes = &cteScope{parent: inherited, local: make(map[string]relation)}
		start++
		recursive := p.isKeyword(start, end, "RECURSIVE") || p.engine == "sqlserver"
		if p.isKeyword(start, end, "RECURSIVE") {
			start++
		}
		for start < end && nameToken(p.tokens[start]) {
			cte := p.tokens[start]
			columns, body := p.columnList(start+1, end)
			if !p.isKeyword(body, end, "AS") {
				break
			}
			body++
			if p.engine == "postgres" {
				if p.isKeyword(body, end, "NOT") {
					body++
				}
				if p.isKeyword(body, end, "MATERIALIZED") {
					body++
				}
			}
			if body >= end || !symbol(p.tokens[body], "(") {
				break
			}
			key := nameKey(cte, p.engine)
			local := relation{path: []Token{cte}, projection: &projection{names: columns}}
			if recursive {
				// La autorreferencia puede usar nombres explícitos sin crear ciclos.
				ctes.local[key] = local
			}
			inner := tokenRange{body + 1, min(p.ends[body], end)}
			if p.inside(body, end, cursor) {
				return p.query(inner, outer, ctes, cursor, depth+1)
			}
			if columns == nil {
				local.projection = p.query(inner, nil, ctes, -1, depth+1).output
				if local.projection == nil {
					local.projection = &projection{}
				}
			}
			ctes.local[key] = local
			start = p.next(body, end)
			if start >= end || !symbol(p.tokens[start], ",") {
				break
			}
			start++
		}
	}

	branch := p.setBranch(tokenRange{start, end}, cursor)
	if branch.start < branch.end && symbol(p.tokens[branch.start], "(") {
		// Los operadores de conjunto admiten ramas completas entre paréntesis.
		open := branch.start
		return p.query(tokenRange{open + 1, min(p.ends[open], branch.end)}, outer, ctes, cursor, depth+1)
	}
	local, derived := p.sources(branch, outer, ctes, depth)
	visible := append(slices.Clone(local), outer...)
	for i := branch.start; cursor >= 0 && i < branch.end; i = p.next(i, branch.end) {
		if !symbol(p.tokens[i], "(") || !p.inside(i, branch.end, cursor) {
			continue
		}
		inner := tokenRange{i + 1, min(p.ends[i], branch.end)}
		if correlation, ok := derived[i]; ok {
			return p.query(inner, correlation, ctes, cursor, depth+1)
		}
		if nested, found := p.nestedQuery(inner, cursor); found {
			return p.query(nested, visible, ctes, cursor, depth+1)
		}
	}
	result := queryScope{sources: visible, ctes: ctes}
	if cursor < 0 {
		result.output = p.project(branch, visible)
	}
	return result
}

func (p scopeParser) isKeyword(i, end int, text string) bool {
	return i < end && keyword(p.tokens[i]) == text
}

func (p scopeParser) columnList(i, end int) ([]string, int) {
	if i >= end || !symbol(p.tokens[i], "(") {
		return nil, i
	}
	close := min(p.ends[i], end)
	names := []string{}
	for j := i + 1; j < close; j++ {
		t := p.tokens[j]
		if (j-i)%2 == 1 {
			if !nameToken(t) {
				return nil, i
			}
			names = append(names, resultName(t, p.engine))
		} else if !symbol(t, ",") {
			return nil, i
		}
	}
	return names, p.next(i, end)
}

func (p scopeParser) setBranch(span tokenRange, cursor int) tokenRange {
	for i := span.start; i < span.end; i = p.next(i, span.end) {
		switch keyword(p.tokens[i]) {
		case "UNION", "INTERSECT", "EXCEPT":
			if p.tokens[i].Start > cursor {
				return tokenRange{span.start, i}
			}
			if p.isKeyword(i+1, span.end, "ALL") || p.isKeyword(i+1, span.end, "DISTINCT") {
				i++
			}
			span.start = i + 1
		}
	}
	return span
}

// Encuentra consultas en expresiones como COALESCE((SELECT ...), 0).
func (p scopeParser) nestedQuery(span tokenRange, cursor int) (tokenRange, bool) {
	for span.start < span.end {
		switch keyword(p.tokens[span.start]) {
		case "SELECT", "WITH", "VALUES":
			return span, true
		}
		found := false
		for i := span.start; i < span.end; i = p.next(i, span.end) {
			if symbol(p.tokens[i], "(") && p.inside(i, span.end, cursor) {
				span = tokenRange{i + 1, min(p.ends[i], span.end)}
				found = true
				break
			}
		}
		if !found {
			break
		}
	}
	return tokenRange{}, false
}

func (p scopeParser) sources(span tokenRange, outer []relation, ctes *cteScope, depth int) ([]relation, map[int][]relation) {
	var local []relation
	var derived map[int][]relation
	inFrom := false
	for i := span.start; i < span.end; i = p.next(i, span.end) {
		t := p.tokens[i]
		source := false
		switch keyword(t) {
		case "FROM":
			if i > span.start+1 && keyword(p.tokens[i-1]) == "DISTINCT" &&
				(keyword(p.tokens[i-2]) == "IS" || keyword(p.tokens[i-2]) == "NOT") {
				continue
			}
			source, inFrom = true, true
		case "JOIN", "APPLY":
			source = inFrom
		case "UPDATE":
			source, inFrom = i == span.start, i == span.start
		case "INTO":
			switch keyword(p.tokens[span.start]) {
			case "INSERT", "MERGE", "REPLACE":
				source = true
			}
		case "WHERE", "GROUP", "HAVING", "ORDER", "LIMIT", "OFFSET", "FETCH", "RETURNING", "SET", "VALUES", "SELECT":
			inFrom = false
		default:
			source = inFrom && symbol(t, ",")
		}
		if !source {
			continue
		}
		start := i + 1
		lateral := keyword(t) == "APPLY" || p.isKeyword(start, span.end, "LATERAL")
		if p.isKeyword(start, span.end, "LATERAL") || p.isKeyword(start, span.end, "ONLY") {
			start++
		}
		if start >= span.end {
			continue
		}
		var r relation
		next := start
		if symbol(p.tokens[start], "(") {
			close := min(p.ends[start], span.end)
			inner := tokenRange{start + 1, close}
			correlation := outer
			if lateral {
				correlation = append(slices.Clone(local), outer...)
			}
			if derived == nil {
				derived = make(map[int][]relation)
			}
			derived[start] = correlation
			next = p.next(start, span.end)
			r.alias, next = p.alias(next, span.end)
			if r.alias.Text == "" {
				// Sin alias no se ofrece un nombre de tabla inventado.
				i = next - 1
				continue
			}
			names, after := p.columnList(next, span.end)
			if names != nil {
				r.projection, next = &projection{names: names}, after
			} else {
				r.projection = p.query(inner, correlation, ctes, -1, depth+1).output
				if r.projection == nil {
					r.projection = &projection{}
				}
			}
			r.path = []Token{r.alias}
		} else {
			r.path, next = p.identifierPath(start, span.end)
			if len(r.path) == 0 {
				continue
			}
			// Las funciones de tabla tienen columnas propias; no heredan las de una tabla homónima.
			if keyword(t) != "INTO" && next < span.end && symbol(p.tokens[next], "(") {
				r.projection = &projection{}
				next = p.next(next, span.end)
			}
			r.alias, next = p.alias(next, span.end)
			if r.projection == nil && len(r.path) == 1 {
				for scope := ctes; scope != nil; scope = scope.parent {
					if cte, ok := scope.local[nameKey(r.path[0], p.engine)]; ok {
						r.projection = cte.projection
						break
					}
				}
			}
		}
		local = append(local, r)
		i = next - 1
	}
	return local, derived
}

func (p scopeParser) identifierPath(start, end int) ([]Token, int) {
	i := start
	var path []Token
	for i < end && nameToken(p.tokens[i]) {
		path = append(path, p.tokens[i])
		i++
		if p.engine == "sqlserver" && len(path) == 1 && i+2 < end &&
			symbol(p.tokens[i], ".") && symbol(p.tokens[i+1], ".") && nameToken(p.tokens[i+2]) {
			path = append(path, Token{})
			i += 2
			continue
		}
		if i+1 >= end || !symbol(p.tokens[i], ".") || !nameToken(p.tokens[i+1]) {
			break
		}
		i++
	}
	return path, i
}

func (p scopeParser) alias(i, end int) (Token, int) {
	if p.isKeyword(i, end, "AS") {
		i++
	}
	if i < end && nameToken(p.tokens[i]) && !stopAliases[keyword(p.tokens[i])] {
		return p.tokens[i], i + 1
	}
	return Token{}, i
}
