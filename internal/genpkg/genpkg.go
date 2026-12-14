package genpkg

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/build"
	"go/constant"
	"go/format"
	"go/importer"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// Replace go/build's compile-time GOROOT (baked into glj at build time)
// with whatever the on-PATH `go` reports, so the source importer and any
// subsequent `go` exec resolve against the user's actual Go install.
var configureGoRoot = sync.OnceFunc(func() {
	out, err := exec.Command("go", "env", "GOROOT").Output()
	if err == nil {
		if goroot := strings.TrimSpace(string(out)); goroot != "" {
			build.Default.GOROOT = goroot
		}
	}
})

type (
	Options struct {
		writer io.Writer
	}

	Option func(*Options)

	export struct {
		name string
		obj  types.Object
	}
)

func WithWriter(w io.Writer) Option {
	return func(o *Options) {
		o.writer = w
	}
}

func GenPkgs(packages []string, options ...Option) {
	opts := &Options{
		writer: os.Stdout,
	}
	for _, opt := range options {
		opt(opts)
	}

	sortedPackageNames, packageExports := collectExportedObjects(packages)
	printGeneratedCode(opts.writer, sortedPackageNames, packageExports)
}

func collectExportedObjects(packages []string) ([]string, map[string][]export) {
	var packageNames []string
	packageExports := map[string][]export{}
	if len(packages) == 0 {
		return packageNames, packageExports
	}

	compiled := exportImporter(packages)
	var source types.Importer

	for _, packageName := range packages {
		packageData := importExportData(compiled, packageName)
		if packageData == nil {
			compiled = nil
			if source == nil {
				configureGoRoot()
				source = importer.ForCompiler(token.NewFileSet(), "source", nil)
			}
			var err error
			packageData, err = source.Import(packageName)
			if err != nil {
				panic(err)
			}
		}

		var exportedObjects []export
		for _, exportedObjectName := range packageData.Scope().Names() {
			object := packageData.Scope().Lookup(exportedObjectName)
			if isEligibleForExport(object, packageName) {
				exportedObjects = append(exportedObjects, export{
					name: exportedObjectName,
					obj:  object,
				})
			}
		}

		if len(exportedObjects) > 0 {
			packageExports[packageName] = exportedObjects
			packageNames = append(packageNames, packageName)
		}
	}

	sort.Strings(packageNames)

	return packageNames, packageExports
}

// Ask Go for the export archives in one invocation so Go can reuse its build
// cache and resolve imports with the caller's module and build settings.
func exportImporter(packages []string) types.Importer {
	args := append([]string{"list", "-deps", "-export", "-json=ImportPath,Export", "--"}, packages...)
	data, err := exec.Command("go", args...).Output()
	if err != nil {
		return nil
	}
	archives := make(map[string]string)
	dec := json.NewDecoder(bytes.NewReader(data))
	for {
		var pkg struct{ ImportPath, Export string }
		err := dec.Decode(&pkg)
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil
		}
		if pkg.Export != "" {
			archives[pkg.ImportPath] = pkg.Export
		}
	}
	return importer.ForCompiler(token.NewFileSet(), "gc", func(path string) (io.ReadCloser, error) {
		return os.Open(archives[path])
	})
}

func importExportData(imp types.Importer, path string) (pkg *types.Package) {
	if imp == nil {
		return nil
	}
	// The Go tool on PATH can emit a newer archive format than this
	// executable can read. The standard library importer can panic on it.
	defer func() {
		if recover() != nil {
			pkg = nil
		}
	}()
	pkg, err := imp.Import(path)
	if err != nil {
		return nil
	}
	return pkg
}

func isEligibleForExport(object types.Object, packageName string) bool {
	if !object.Exported() {
		return false
	}

	if _, isIllegalType := object.(*types.Builtin); isIllegalType {
		return false
	}

	// Reject generic types (types with type parameters)
	if typeName, ok := object.(*types.TypeName); ok {
		if named, ok := typeName.Type().(*types.Named); ok {
			if named.TypeParams() != nil && named.TypeParams().Len() > 0 {
				return false
			}
		}
	}

	// Reject generic functions (functions with type parameters)
	if fn, ok := object.(*types.Func); ok {
		sig := fn.Type().(*types.Signature)
		if sig.TypeParams() != nil && sig.TypeParams().Len() > 0 {
			return false
		}
	}

	return true
}

func printGeneratedCode(w io.Writer, packageNames []string, packageExports map[string][]export) {
	builder := createHeaderBuilder(packageNames)
	createFunctionBuilder(builder, packageNames, packageExports)

	formattedCode, err := format.Source([]byte(builder.String()))
	if err != nil {
		panic(err)
	}

	if _, err := w.Write(formattedCode); err != nil {
		panic(err)
	}
	if wc, ok := w.(io.Closer); ok {
		if err := wc.Close(); err != nil {
			panic(err)
		}
	}
}

func createHeaderBuilder(packageNames []string) *strings.Builder {
	builder := &strings.Builder{}

	builder.WriteString("// GENERATED FILE. DO NOT EDIT.\n")
	builder.WriteString("package gljimports\n\n")
	builder.WriteString("import (\n")

	reflectImported := false
	pkgMapImported := false

	for _, packageName := range packageNames {
		if packageName == "reflect" {
			reflectImported = true
		}
		if packageName == "github.com/glojurelang/glojure/pkg/pkgmap" {
			pkgMapImported = true
		}
		aliasName := strings.NewReplacer(".", "_", "/", "_", "-", "_").Replace(packageName)
		builder.WriteString(fmt.Sprintf("\t%s \"%s\"\n", aliasName, packageName))
	}
	if !reflectImported {
		builder.WriteString("\t\"reflect\"\n")
	}
	if !pkgMapImported {
		builder.WriteString("\t\"github.com/glojurelang/glojure/pkg/pkgmap\"\n")
	}

	builder.WriteString(")\n\n")

	// Ensure reflect stays "used" even when no exported TypeNames
	// reference it (e.g. an empty gljdeps.edn).
	builder.WriteString("var _ = reflect.TypeOf\n\n")

	builder.WriteString(`func init() {
	pkgmap.SetLoader(RegisterImports)
}

`)

	return builder
}

func createFunctionBuilder(builder *strings.Builder, packageNames []string, packageExports map[string][]export) {
	builder.WriteString("func RegisterImports(_register func(string, interface{})) {\n")

	first := true
	for _, packageName := range packageNames {
		if !first {
			builder.WriteString("\n")
		}
		first = false
		addPackageSection(builder, packageName, packageExports[packageName])
	}

	builder.WriteString("}\n")
}

func addPackageSection(builder *strings.Builder, packageName string, packageExports []export) {
	builder.WriteString(fmt.Sprintf("\t// package %s\n", packageName))
	builder.WriteString("\t////////////////////////////////////////\n")

	packageAlias := replaceSpecChars(packageName)

	for _, exportedObject := range packageExports {
		declareExportedObject(builder, exportedObject, packageName, packageAlias)
	}
}

func replaceSpecChars(value string) string {
	return strings.NewReplacer(".", "_", "/", "_", "-", "_").Replace(value)
}

func declareExportedObject(builder *strings.Builder, exportedObject export, packageName string, packageAlias string) {
	globalName := fmt.Sprintf("%s.%s", packageName, exportedObject.name)
	aliasName := fmt.Sprintf("%s.%s", packageAlias, exportedObject.name)

	decl := getDeclaration(exportedObject.obj, globalName, aliasName)

	for _, line := range strings.Split(decl, "\n") {
		builder.WriteRune('\t')
		builder.WriteString(line)
		builder.WriteRune('\n')
	}
}

func getDeclaration(object types.Object, globalName string, aliasName string) string {
	switch concreteObject := object.(type) {
	case *types.Const:
		return getConstDeclaration(concreteObject, globalName, aliasName)
	case *types.Func:
		return fmt.Sprintf("_register(%q, %s)", globalName, aliasName)
	case *types.Var:
		return getVarDeclaration(concreteObject, globalName, aliasName)
	case *types.TypeName:
		return getTypeNameDeclaration(concreteObject, globalName, aliasName)
	default:
		panic(fmt.Errorf("unknown type %T (%v)", object, object))
	}
}

func getConstDeclaration(object *types.Const, globalName string, aliasName string) string {
	value := object.Val()

	switch value.Kind() {
	case constant.Bool, constant.String, constant.Complex:
		return fmt.Sprintf("_register(%q, %s)", globalName, aliasName)
	case constant.Int:
		val := aliasName
		if intType := getTypedInt(value.ExactString()); intType != "" {
			val = fmt.Sprintf("%s(%s)", intType, val)
		}
		return fmt.Sprintf("_register(%q, %s)", globalName, val)
	case constant.Float:
		return fmt.Sprintf("_register(%q, float64(%s))", globalName, aliasName)
	default:
		panic(fmt.Errorf("unknown constant type: %s", value.Kind()))
	}
}

func getVarDeclaration(object *types.Var, globalName string, aliasName string) string {
	typeName := object.Type().String()

	if typeName == "sync.Mutex" || typeName == "sync.RWMutex" {
		return fmt.Sprintf("_register(%q, &%s)", globalName, aliasName)
	}

	return fmt.Sprintf("_register(%q, %s)", globalName, aliasName)
}

func getTypeNameDeclaration(object *types.TypeName, globalName string, aliasName string) string {
	ret := fmt.Sprintf("_register(%q, reflect.TypeOf((*%s)(nil)).Elem())", globalName, aliasName)
	if _, ok := object.Type().Underlying().(*types.Struct); ok {
		// register with a * prepended to the name _within_ the package
		// first, split globalName into package and name
		parts := strings.Split(globalName, ".")
		name := parts[len(parts)-1]
		name = "*" + name
		fullName := strings.Join(append(parts[:len(parts)-1], name), ".")
		ret += fmt.Sprintf("\n_register(%q, reflect.TypeOf((*%s)(nil)))", fullName, aliasName)
	}
	return ret
}

var (
	goarchIntSize = map[string]int{
		"386":      32,
		"amd64":    64,
		"arm":      32,
		"arm64":    64,
		"mips":     32,
		"mips64":   64,
		"mipsle":   32,
		"mips64le": 64,
		"ppc64":    64,
		"ppc64le":  64,
		"riscv64":  64,
		"s390x":    64,
		"wasm":     64,
	}
)

// getTypedInt derives the type of the integer literal from its string
// representation. Use the smallest type >= int that can represent the value.
func getTypedInt(value string) string {
	goarch := os.Getenv("GOARCH")
	intSize, ok := goarchIntSize[goarch]
	if !ok {
		panic(fmt.Errorf("unknown GOARCH %q", goarch))
	}
	// min/max based on intSize
	minInt := int64(-1 << (intSize - 1))
	maxInt := int64(1<<(intSize-1) - 1)

	if v, err := strconv.ParseInt(value, 10, 0); err == nil && v >= minInt && v <= maxInt {
		return ""
	} else if v, err := strconv.ParseInt(value, 10, 32); err == nil && v >= -2147483648 && v <= 2147483647 {
		return "int32"
	} else if v, err := strconv.ParseUint(value, 10, 32); err == nil && v <= 4294967295 {
		return "uint32"
	} else if v, err := strconv.ParseInt(value, 10, 64); err == nil && v >= -9223372036854775808 && v <= 9223372036854775807 {
		return "int64"
	} else if _, err := strconv.ParseUint(value, 10, 64); err == nil {
		return "uint64"
	} else {
		panic(fmt.Errorf("cannot determine type of integer literal %s", value))
	}
}
