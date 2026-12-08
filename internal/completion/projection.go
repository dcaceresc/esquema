package completion

import "strings"

func (p scopeParser) project(span tokenRange, sources []relation) *projection {
	output := &projection{}
	if !p.isKeyword(span.start, span.end, "SELECT") {
		return output
	}
	start := span.start + 1
	if p.isKeyword(start, span.end, "ALL") || p.isKeyword(start, span.end, "DISTINCT") {
		start++
		if p.engine == "postgres" && p.isKeyword(start, span.end, "ON") {
			start++
			if start < span.end && symbol(p.tokens[start], "(") {
				start = p.next(start, span.end)
			}
		}
	}
	if p.engine == "sqlserver" && p.isKeyword(start, span.end, "TOP") {
		start++
		if start < span.end {
			start = p.next(start, span.end)
		}
		if p.isKeyword(start, span.end, "PERCENT") {
			start++
		}
		if p.isKeyword(start, span.end, "WITH") && p.isKeyword(start+1, span.end, "TIES") {
			start += 2
		}
	}
	for i := start; i < span.end; i = p.next(i, span.end) {
		t := p.tokens[i]
		switch keyword(t) {
		case "FROM", "INTO", "WHERE", "GROUP", "HAVING", "ORDER", "LIMIT", "OFFSET", "FETCH", "FOR", "WINDOW":
			p.projectItem(output, tokenRange{start, i}, sources)
			return output
		}
		if symbol(t, ",") {
			p.projectItem(output, tokenRange{start, i}, sources)
			start = i + 1
		}
	}
	p.projectItem(output, tokenRange{start, span.end}, sources)
	return output
}

func (p scopeParser) projectItem(output *projection, span tokenRange, sources []relation) {
	if span.start >= span.end {
		return
	}
	last := p.tokens[span.end-1]
	if symbol(last, "*") {
		if span.end-span.start == 1 {
			output.stars = append(output.stars, visibleRelations(sources, p.engine)...)
			return
		}
		if symbol(p.tokens[span.end-2], ".") {
			path, end := p.identifierPath(span.start, span.end-2)
			if len(path) > 0 && end == span.end-2 {
				if source, ok := qualifiedRelation(sources, path, p.engine); ok {
					output.stars = append(output.stars, source)
				}
				return
			}
		}
	}
	if !nameToken(last) || stopAliases[keyword(last)] || (p.engine == "postgres" && !last.Quoted && strings.HasPrefix(last.Text, "$")) {
		return
	}
	if path, end := p.identifierPath(span.start, span.end); len(path) > 0 && end == span.end {
		output.names = append(output.names, resultName(last, p.engine))
		return
	}

	if span.end-span.start == 1 {
		return
	}
	previous := p.tokens[span.end-2]
	if keyword(previous) == "AS" || (last.Start > previous.End && canEndProjection(previous)) {
		// Para expresiones solo se ofrece un nombre si se reconoce un alias.
		output.names = append(output.names, resultName(last, p.engine))
	}
}

func canEndProjection(token Token) bool {
	switch keyword(token) {
	case "AND", "OR", "NOT", "IS", "LIKE", "ILIKE", "ESCAPE", "BETWEEN", "IN", "COLLATE", "AT", "TIME", "ZONE", "WHEN", "THEN", "ELSE", "AS":
		return false
	}
	return token.Kind == "identifier" || token.Kind == "string" || symbol(token, ")")
}

func visibleRelations(sources []relation, engine string) []relation {
	seen := make(map[string]bool)
	var visible []relation
	for _, source := range sources {
		name := source.alias
		if name.Text == "" {
			name = source.path[len(source.path)-1]
		}
		key := nameKey(name, engine)
		if !seen[key] {
			seen[key] = true
			visible = append(visible, source)
		}
	}
	return visible
}

func qualifiedRelation(sources []relation, path []Token, engine string) (relation, bool) {
	for _, source := range sources {
		if source.alias.Text != "" {
			if len(path) == 1 && nameKey(source.alias, engine) == nameKey(path[0], engine) {
				return source, true
			}
			continue
		}
		if len(path) > len(source.path) {
			continue
		}
		matches := true
		for i, part := range source.path[len(source.path)-len(path):] {
			if nameKey(part, engine) != nameKey(path[i], engine) {
				matches = false
				break
			}
		}
		if matches {
			return source, true
		}
	}
	return relation{}, false
}

func localRelations(scope *cteScope, engine string) []string {
	seen := make(map[string]bool)
	var names []string
	for ; scope != nil; scope = scope.parent {
		for key, local := range scope.local {
			if !seen[key] {
				seen[key] = true
				names = append(names, resultName(local.path[0], engine))
			}
		}
	}
	return names
}

func (r relation) label(engine string) string {
	if r.alias.Text != "" {
		return resultName(r.alias, engine)
	}
	var parts []string
	for _, part := range r.path {
		parts = append(parts, resultName(part, engine))
	}
	return strings.Join(parts, ".")
}
