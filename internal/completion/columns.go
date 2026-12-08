package completion

import "github.com/dcaceresc/esquema/internal/db"

func relationsForColumns(ctx Context) ([]relation, bool) {
	if ctx.Want != "" {
		return nil, false
	}
	if len(ctx.qualifier) == 0 {
		return visibleRelations(ctx.scope.sources, ctx.engine), false
	}
	if source, ok := qualifiedRelation(ctx.scope.sources, ctx.qualifier, ctx.engine); ok {
		return []relation{source}, true
	}
	if len(ctx.scope.sources) == 0 {
		// En un documento incompleto todavía puede escribirse una tabla calificada.
		return []relation{{path: ctx.qualifier}}, false
	}
	return nil, false
}

// ColumnSources devuelve únicamente los objetos persistentes necesarios para completar el cursor.
func ColumnSources(ctx Context, objects []db.Object) []db.Object {
	sources, _ := relationsForColumns(ctx)
	var dependencies []db.Object
	visitColumns(ctx, objects, sources, func(_ relation, object db.Object) {
		dependencies = append(dependencies, object)
	}, nil)
	return dependencies
}

func visitColumns(ctx Context, objects []db.Object, sources []relation, catalog func(relation, db.Object), projected func(relation, string)) {
	seenCatalog := make(map[db.Object]bool)
	seenLocal := make(map[*projection]bool)
	type item struct{ root, source relation }
	var stack []item
	for i := len(sources) - 1; i >= 0; i-- {
		stack = append(stack, item{root: sources[i], source: sources[i]})
	}
	for len(stack) > 0 {
		last := len(stack) - 1
		root, source := stack[last].root, stack[last].source
		stack = stack[:last]
		if projection := source.projection; projection != nil {
			if seenLocal[projection] {
				continue
			}
			seenLocal[projection] = true
			if projected != nil {
				for _, name := range projection.names {
					projected(root, name)
				}
			}
			for i := len(projection.stars) - 1; i >= 0; i-- {
				stack = append(stack, item{root: root, source: projection.stars[i]})
			}
			continue
		}
		path := source.path
		if len(path) == 3 && ctx.engine != "mysql" && ctx.database != "" && definitionNameMatches(path[0], ctx.database, ctx.engine) {
			path = path[1:]
		}
		if len(path) == 0 || len(path) > 2 {
			continue
		}
		name := path[len(path)-1]
		for _, object := range objects {
			if seenCatalog[object] || (object.Kind != "table" && object.Kind != "view") ||
				!definitionNameMatches(name, object.Name, ctx.engine) ||
				(len(path) == 2 && path[0].Text != "" && !definitionNameMatches(path[0], object.Schema, ctx.engine)) {
				continue
			}
			seenCatalog[object] = true
			catalog(root, object)
		}
	}
}
