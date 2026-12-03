// Package rules imports every rule package so their init functions
// register the rules in the catalog.
package rules

import (
	_ "github.com/timosha/pgxlint/internal/rules/acquirerelease"
	_ "github.com/timosha/pgxlint/internal/rules/batchclose"
	_ "github.com/timosha/pgxlint/internal/rules/beginfunchint"
	_ "github.com/timosha/pgxlint/internal/rules/beginnerunchecked"
	_ "github.com/timosha/pgxlint/internal/rules/conninservice"
	_ "github.com/timosha/pgxlint/internal/rules/errorischeck"
	_ "github.com/timosha/pgxlint/internal/rules/execinloop"
	_ "github.com/timosha/pgxlint/internal/rules/externalcallintx"
	_ "github.com/timosha/pgxlint/internal/rules/missingrollback"
	_ "github.com/timosha/pgxlint/internal/rules/namedargsmix"
	_ "github.com/timosha/pgxlint/internal/rules/pgerrorcode"
	_ "github.com/timosha/pgxlint/internal/rules/placeholdercount"
	_ "github.com/timosha/pgxlint/internal/rules/poolconfig"
	_ "github.com/timosha/pgxlint/internal/rules/poolstatmetrics"
	_ "github.com/timosha/pgxlint/internal/rules/queryrowscanerr"
	_ "github.com/timosha/pgxlint/internal/rules/rollbacknodefer"
	_ "github.com/timosha/pgxlint/internal/rules/rowsclosemissing"
	_ "github.com/timosha/pgxlint/internal/rules/rowserrmissing"
	_ "github.com/timosha/pgxlint/internal/rules/rowtomissing"
	_ "github.com/timosha/pgxlint/internal/rules/sqlerrnorows"
	_ "github.com/timosha/pgxlint/internal/rules/stdlibimport"
	_ "github.com/timosha/pgxlint/internal/rules/tracermissing"
	_ "github.com/timosha/pgxlint/internal/rules/txpoolbypass"
	_ "github.com/timosha/pgxlint/internal/rules/txuseafterclose"
	_ "github.com/timosha/pgxlint/internal/rules/v4import"
)
