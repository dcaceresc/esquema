package completion

import (
	"strings"

	"github.com/dcaceresc/esquema/internal/db"
)

// DefinitionsAt busca el identificador completo bajo el cursor en el catálogo actual.
func DefinitionsAt(text string, cursor int, insert bool, engine, database string, catalog []db.Object) []db.Object {
	ts := tokens(text, engine)
	isDot := func(i int) bool { return ts[i].Kind == "symbol" && ts[i].Text == "." }
	isName := func(i int) bool {
		t := ts[i]
		if t.Kind != "identifier" || !t.Closed || t.Text == "" {
			return false
		}
		if !t.Quoted {
			return true
		}
		switch text[t.Start] {
		case '[':
			return engine == "sqlserver"
		case '`':
			return engine == "mysql"
		default:
			return engine != "mysql"
		}
	}
	for i, t := range ts {
		if cursor < t.Start || cursor > t.End || (cursor == t.End && !insert) {
			continue
		}
		if isDot(i) && i > 0 && i+1 < len(ts) && isName(i-1) && isName(i+1) {
			i--
		}
		if !isName(i) {
			return nil
		}
		first, last := i, i
		for first >= 2 && isDot(first-1) && isName(first-2) {
			first -= 2
		}
		for last+2 < len(ts) && isDot(last+1) && isName(last+2) {
			last += 2
		}
		omittedSchema := false
		if engine == "sqlserver" && database != "" && first == last {
			switch {
			case first >= 3 && isDot(first-1) && isDot(first-2) && isName(first-3) && definitionNameMatches(ts[first-3], database, engine):
				first -= 3
				omittedSchema = true
			case last+3 < len(ts) && isDot(last+1) && isDot(last+2) && isName(last+3) && definitionNameMatches(ts[first], database, engine):
				last += 3
				omittedSchema = true
			}
		}
		if (first > 0 && isDot(first-1)) || (last+1 < len(ts) && isDot(last+1)) {
			return nil
		}
		shadowed := first == last && definitionCTE(ts, i, engine)
		if omittedSchema {
			first = last
		}
		if last-first == 4 && engine != "mysql" && database != "" && definitionNameMatches(ts[first], database, engine) {
			first += 2
		}
		if last-first > 2 {
			return nil
		}
		var matches []db.Object
		for _, object := range catalog {
			switch object.Kind {
			case "table", "view":
				if shadowed {
					continue
				}
			case "procedure", "function":
			default:
				continue
			}
			if definitionNameMatches(ts[last], object.Name, engine) && (first == last || definitionNameMatches(ts[first], object.Schema, engine)) {
				matches = append(matches, object)
			}
		}
		return matches
	}
	return nil
}

// Evita confundir nombres locales de un WITH con tablas o vistas del catálogo.
func definitionCTE(ts []Token, at int, engine string) bool {
	keyword := func(i int, word string) bool {
		return i < len(ts) && ts[i].Kind == "identifier" && !ts[i].Quoted && strings.EqualFold(ts[i].Text, word)
	}
	symbol := func(i int, value string) bool {
		return i < len(ts) && ts[i].Kind == "symbol" && ts[i].Text == value
	}
	skipGroup := func(i int) int {
		depth := 0
		for ; i < len(ts); i++ {
			if symbol(i, "(") {
				depth++
			} else if symbol(i, ")") {
				depth--
				if depth == 0 {
					return i + 1
				}
			}
		}
		return i
	}
	reference := ts[at]
	name := reference.Text
	if engine == "postgres" && !reference.Quoted {
		name = strings.ToLower(name)
	}
	var code []Token
	for _, t := range ts {
		if t.Start == reference.Start {
			at = len(code)
		}
		if t.Kind != "comment" {
			code = append(code, t)
		}
	}
	ts = code
	for start := at; start >= 0 && !symbol(start, ";"); start-- {
		if !keyword(start, "WITH") {
			continue
		}
		i := start + 1
		recursive := keyword(i, "RECURSIVE")
		if recursive {
			i++
		}
		for i < len(ts) && ts[i].Kind == "identifier" {
			declaration := i
			cte := ts[i]
			i++
			if symbol(i, "(") {
				i = skipGroup(i)
			}
			if !keyword(i, "AS") {
				break
			}
			i++
			if keyword(i, "NOT") {
				i++
			}
			if keyword(i, "MATERIALIZED") {
				i++
			}
			if !symbol(i, "(") {
				break
			}
			end := skipGroup(i)
			if definitionNameMatches(cte, name, engine) && (at == declaration || at >= end || ((recursive || engine == "sqlserver") && at >= i)) {
				return true
			}
			i = end
			if !symbol(i, ",") {
				break
			}
			i++
		}
	}
	return false
}

func definitionNameMatches(token Token, name, engine string) bool {
	if engine == "postgres" {
		if !token.Quoted {
			token.Text = strings.ToLower(token.Text)
		}
		return token.Text == name
	}
	return strings.EqualFold(token.Text, name)
}
