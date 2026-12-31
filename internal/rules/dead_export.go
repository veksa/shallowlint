package rules

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/veksa/shallowlint/internal/config"
	"github.com/veksa/shallowlint/internal/model"
	"github.com/veksa/shallowlint/internal/textorder"
)

// deadExport is `dead-export`: an exported top-level item nothing alive reaches. Liveness starts at the entry points
// — files a platform or tool starts, items a framework builds by an annotation or a base type, class names in
// manifests, a library's public surface — and flows over the references of code that is not a test: a member keeps
// its type alive and a type its members, an implementation of a live interface is alive, and a name alive in one
// platform variant keeps the same name in the others alive. A test never keeps code alive. An item is reported as
// never used, used only by tests, or used only by other dead code; a file whose every item is dead is one finding.
func deadExport(c *context) []Finding {
	return c.live().findings()
}

// Framework annotations that make the framework build or call an item by itself, by their last name segment.
var entryAnnotations = map[string]bool{
	// Spring and its stereotypes.
	"Component": true, "Service": true, "Repository": true, "Controller": true, "RestController": true,
	"Configuration": true, "Bean": true, "SpringBootApplication": true, "Scheduled": true, "EventListener": true,
	"KafkaListener": true, "RabbitListener": true, "JmsListener": true, "ControllerAdvice": true,
	"RestControllerAdvice": true, "ConfigurationProperties": true, "Aspect": true,
	"TransactionalEventListener": true, "ExceptionHandler": true, "RequestMapping": true, "GetMapping": true,
	"PostMapping": true, "PutMapping": true, "DeleteMapping": true, "PatchMapping": true,
	// JPA.
	"Entity": true, "Embeddable": true, "MappedSuperclass": true, "Converter": true,
	// NestJS: a module, controller or provider is listed in a module, but a class Nest finds by its decorator is not.
	"Module": true, "Catch": true, "WebSocketGateway": true, "Resolver": true, "Processor": true,
	// Android and Kotlin: Hilt, Room, Compose previews, R8 keeps, JVM entry points.
	"HiltAndroidApp": true, "AndroidEntryPoint": true, "HiltViewModel": true, "HiltWorker": true, "Database": true,
	"Dao": true, "Preview": true, "Keep": true,
	// Swift.
	"main": true, "objc": true, "UIApplicationMain": true, "NSApplicationMain": true, "IBAction": true,
	"IBOutlet": true, "IBDesignable": true, "_cdecl": true, "_dynamicReplacement": true,
	// Rust.
	"no_mangle": true, "export_name": true, "proc_macro": true, "proc_macro_derive": true,
	"proc_macro_attribute": true, "wasm_bindgen": true, "tokio::main": true,
	// Python frameworks register what they decorate.
	"route": true, "get": true, "post": true, "put": true, "delete": true, "patch": true, "websocket": true,
	"command": true, "group": true, "task": true, "shared_task": true, "receiver": true, "on_event": true,
	"register": true, "listener": true, "api_view": true, "validator": true, "field_validator": true,
	"model_validator": true, "root_validator": true, "callback": true, "middleware": true, "exception_handler": true,
	// Modal runs what its app object decorates.
	"function": true, "cls": true, "local_entrypoint": true, "asgi_app": true, "wsgi_app": true,
	"web_endpoint": true, "fastapi_endpoint": true, "web_server": true,
}

// csharpEntryAnnotations are the C# attributes that make Unity, ASP.NET or the runtime call what they mark by
// themselves, by name without `Attribute`.
var csharpEntryAnnotations = map[string]bool{
	// Unity: the engine and the editor run these.
	"RuntimeInitializeOnLoadMethod": true, "InitializeOnLoad": true, "InitializeOnLoadMethod": true, "MenuItem": true,
	"ContextMenu": true, "ContextMenuItem": true, "CustomEditor": true, "CustomPropertyDrawer": true,
	"CustomEditorForRenderPipeline": true, "CreateAssetMenu": true, "DidReloadScripts": true, "PostProcessBuild": true,
	"PostProcessScene": true, "OnOpenAsset": true, "SettingsProvider": true, "SettingsProviderGroup": true,
	"MonoPInvokeCallback": true, "Preserve": true, "UxmlElement": true, "ScriptedImporter": true,
	"CustomPreview": true, "DrawGizmo": true, "Shortcut": true, "ClutchShortcut": true, "CustomGridBrush": true,
	// .NET: native and JavaScript callers, module initializers, ASP.NET controllers and hubs.
	"UnmanagedCallersOnly": true, "ModuleInitializer": true, "JSInvokable": true, "JSExport": true,
	"ApiController": true, "Route": true, "HttpGet": true, "HttpPost": true, "HttpPut": true, "HttpDelete": true,
	"HttpPatch": true, "DynamicDependency": true, "Function": true,
	// Roslyn loads analyzers, generators and code fixes by their attribute.
	"DiagnosticAnalyzer": true, "Generator": true, "ExportCodeFixProvider": true, "ExportCodeRefactoringProvider": true,
	// A type of the standard library's namespaces written into the repository: the compiler uses it by name
	// (the frontend marks it).
	"polyfill": true,
}

// csharpEntryBaseTypes are the C# base types Unity or .NET build by themselves, by name: editor hooks, build steps,
// asset importers, hosted services, controllers.
var csharpEntryBaseTypes = map[string]bool{
	// Unity editor and build pipeline.
	"AssetPostprocessor": true, "AssetModificationProcessor": true, "IPreprocessBuildWithReport": true,
	"IPostprocessBuildWithReport": true, "IProcessSceneWithReport": true, "IPreprocessShaders": true,
	"IPreprocessComputeShaders": true, "IActiveBuildTargetChanged": true, "IFilterBuildAssemblies": true,
	"IPostBuildPlayerScriptDLLs": true, "IPreprocessBuild": true, "IPostprocessBuild": true,
	"IUnityLinkerProcessor": true, "BuildPlayerProcessor": true, "ScriptedImporter": true, "AssetImporterEditor": true,
	"ScriptableWizard": true, "SettingsProvider": true, "IPostGenerateGradleAndroidProject": true,
	"AndroidProjectFilesModifier": true,
	// .NET hosting, ASP.NET, Entity Framework design time.
	"BackgroundService": true, "IHostedService": true, "ControllerBase": true, "Controller": true, "Hub": true,
	"IDesignTimeDbContextFactory": true, "Migration": true, "ComponentBase": true, "PageModel": true,
}

// externalComponent is the name of a platform component class a library outside the repository subclasses: a type
// extending one is built by the platform too (`class UploadWorker : lib.UploadWorker`).
var externalComponent = regexp.MustCompile(`(?:Activity|Service|Worker|Receiver|Provider|Application)$`)

// Base types a platform builds by itself, by name: Android components, Expo modules, Apple app, scene and
// extension delegates, JPA converters, Nest guards and interceptors.
var entryBaseTypes = map[string]bool{
	// Android.
	"Activity": true, "AppCompatActivity": true, "ComponentActivity": true, "FragmentActivity": true,
	"Application": true, "Service": true, "IntentService": true, "JobService": true, "LifecycleService": true,
	"Worker": true, "CoroutineWorker": true, "ListenableWorker": true, "RxWorker": true, "BroadcastReceiver": true,
	"ContentProvider": true, "FileProvider": true, "FirebaseMessagingService": true, "TileService": true,
	"AccessibilityService": true, "NotificationListenerService": true, "InputMethodService": true,
	"WallpaperService": true, "DreamService": true, "AppWidgetProvider": true, "GlanceAppWidget": true,
	"GlanceAppWidgetReceiver": true, "ConnectionService": true, "InCallService": true,
	"CallScreeningService": true, "MediaBrowserServiceCompat": true, "MediaBrowserService": true,
	"MediaSessionService": true, "MediaLibraryService": true, "HostApduService": true,
	"RemoteViewsService": true, "ComplicationDataSourceService": true,
	"SuspendingComplicationDataSourceService": true, "WatchFaceService": true, "SuspendingTileService": true,
	"Initializer": true, "ReactActivity": true, "ReactApplication": true, "ReactPackage": true,
	"BaseReactPackage": true, "TurboReactPackage": true, "ReactContextBaseJavaModule": true,
	"ReactActivityDelegate": true, "WearableListenerService": true, "ChooserTargetService": true,
	"AbstractThreadedSyncAdapter": true, "AccountAuthenticatorActivity": true, "AbstractAccountAuthenticator": true,
	// Expo modules.
	"Module": true, "Package": true, "ExpoAppDelegateSubscriber": true, "ReactActivityLifecycleListener": true,
	"ApplicationLifecycleListener": true, "ReactActivityHandler": true, "ReactNativeHostHandler": true,
	"ExpoReactDelegateHandler": true, "AppDelegateSubscriber": true,
	// Apple.
	"App": true, "UIApplicationDelegate": true, "NSApplicationDelegate": true, "UIWindowSceneDelegate": true,
	"UISceneDelegate": true, "WKApplicationDelegate": true, "WKExtensionDelegate": true, "Widget": true,
	"WidgetBundle": true, "AppIntent": true, "AppShortcutsProvider": true, "AppIntentsPackage": true,
	"PreviewProvider": true, "NSExtensionRequestHandling": true, "UNNotificationServiceExtension": true,
	"UNNotificationContentExtension": true, "RPBroadcastSampleHandler": true, "ControlWidget": true,
	"NSFileProviderReplicatedExtension": true, "WidgetConfigurationIntent": true, "LiveActivityIntent": true,
	"CLKComplicationDataSource": true, "UIApplication": true, "NSApplication": true,
	// JPA, Spring.
	"AttributeConverter": true, "CommandLineRunner": true, "ApplicationRunner": true, "WebMvcConfigurer": true,
	// NestJS guards, interceptors, pipes, filters, middleware.
	"CanActivate": true, "NestInterceptor": true, "PipeTransform": true, "ExceptionFilter": true,
	"NestMiddleware": true, "OnModuleInit": true, "OnApplicationBootstrap": true,
}

// variantFolder is a Gradle source set or a build variant folder: the same class under src/debug and src/release
// is one class built two ways.
var variantFolder = regexp.MustCompile(`/src/[A-Za-z]+/(java|kotlin|swift)/`)

type liveness struct {
	c        *context
	f        *facts
	cfg      config.DeadExport
	alive    map[string]bool
	loaded   map[string]bool
	queue    []string
	modQueue []string
	// out holds, by top-level item, the references of code inside it; moduleLevel the module-level ones, by module.
	out         map[string][]*model.Reference
	moduleLevel map[string][]*model.Reference
	// implementers are the top-level types that name a supertype, by language and supertype name.
	implementers map[string][]*model.Item
	variants     map[string][]*model.Item
	byModule     map[string][]*model.Item
	// sets are the values of each closed set (model.Item.Set), by module and the set's name.
	sets        map[string][]*model.Item
	importsFrom map[string][]model.ImportEdge
	projectOf   map[string]string
	moduleFiles map[string][]string
	tops        []*model.Item
	entryFiles  map[string]bool
	surface     map[string]bool
	// api are the classes whose public members are called from outside the code: ones an entry file declares, and
	// ones an entry annotation starts.
	api map[string]bool
	// libs are the project configs read as libraries.
	libs map[string]bool
	// commands are the Go packages with a `main`, true unless it is an example; runs the Go modules with a true one,
	// config to folder.
	commands map[string]bool
	runs     map[string]string
	// named are the names a command takes from a file it loads by its import path, by file (model.Entries.Objects).
	named map[string]map[string]bool
	// calledFromAssets are the member names a serialized file calls by name, and started the static methods a build
	// starts by their full names, by type (model.Entries.Members).
	calledFromAssets map[string]bool
	started          map[string][]string
}

func newLiveness(c *context) *liveness {
	d := &liveness{
		c: c, f: c.facts, cfg: c.config.Rules.DeadExport, alive: map[string]bool{}, loaded: map[string]bool{},
		out: map[string][]*model.Reference{}, moduleLevel: map[string][]*model.Reference{},
		implementers: map[string][]*model.Item{}, variants: map[string][]*model.Item{},
		byModule: map[string][]*model.Item{}, sets: map[string][]*model.Item{}, importsFrom: map[string][]model.ImportEdge{},
		projectOf: map[string]string{}, moduleFiles: map[string][]string{}, entryFiles: map[string]bool{},
		surface: map[string]bool{}, api: map[string]bool{}, named: map[string]map[string]bool{},
	}
	for _, module := range c.model.Modules {
		d.projectOf[module.ID] = module.Project
		d.moduleFiles[module.ID] = module.Files
	}
	for _, key := range d.f.itemOrder {
		item := d.f.items[key]
		if item.Parent != nil {
			continue
		}
		d.tops = append(d.tops, item)
		d.byModule[item.Module] = append(d.byModule[item.Module], item)
		if item.Set != "" {
			d.sets[item.Module+"\x00"+item.Set] = append(d.sets[item.Module+"\x00"+item.Set], item)
		}
		language := d.f.languageOf(item.Module)
		for _, super := range item.Supertypes {
			name := lastSegment(super)
			d.implementers[language+":"+name] = append(d.implementers[language+":"+name], item)
		}
		group := d.variantGroup(item)
		d.variants[group] = append(d.variants[group], item)
	}
	// A module only tests import is never loaded unless an entry or a package's surface names it: then its code counts.
	for _, reference := range d.f.references {
		if reference.From == nil {
			d.moduleLevel[reference.Module] = append(d.moduleLevel[reference.Module], reference)
			continue
		}
		if top := d.f.topOf(*reference.From); top != nil {
			d.out[top.Key] = append(d.out[top.Key], reference)
		}
	}
	for _, item := range d.tops {
		d.out[item.Key] = append(d.out[item.Key], d.out[item.Beside]...)
	}
	for _, edge := range c.model.Imports {
		if d.f.isTest(edge.File) {
			continue
		}
		d.importsFrom[edge.From] = append(d.importsFrom[edge.From], edge)
	}
	// Code left out of the model is no item: it runs as its module does, or as the type its method is of.
	for _, use := range c.model.LeftOutUses {
		module := use.Module
		if module == "" {
			module = noModule
		}
		reference := &model.Reference{Target: use.Target, Module: module}
		switch top := d.f.topOf(use.From); {
		case use.Import != "":
			d.importsFrom[module] = append(d.importsFrom[module], model.ImportEdge{From: module, To: use.Import, Kind: "value"})
		case top != nil:
			d.out[top.Key] = append(d.out[top.Key], reference)
		default:
			d.moduleLevel[module] = append(d.moduleLevel[module], reference)
		}
	}
	return d
}

// noModule stands for the module of the files left out of the model that belong to none. They are always loaded.
const noModule = "\x00"

// scripts are the Python and JavaScript files nothing imports whose module-level code calls something: run by hand
// (`python run.py`, `node seed.mjs`), as no import loads them. A call of the repository's code is a reference; one of
// library code alone (`print(total)`) only the frontend tells (model.Scripts), and there a file a test imports is not
// one: importing a script runs it.
func (d *liveness) scripts() []string {
	imported, tested := map[string]bool{}, map[string]bool{}
	for _, edge := range d.c.model.Imports {
		switch {
		case edge.From == edge.To:
		case d.f.isTest(edge.File):
			tested[edge.To] = true
		default:
			imported[edge.To] = true
		}
	}
	var files []string
	seen := map[string]bool{}
	for module, references := range d.moduleLevel {
		if imported[module] {
			continue
		}
		for _, reference := range references {
			if reference.Access == "call" && scriptFile.MatchString(reference.File) && !d.f.isTest(reference.File) &&
				!seen[reference.File] {
				seen[reference.File] = true
				files = append(files, reference.File)
			}
		}
	}
	works := map[string]bool{}
	for _, file := range d.c.model.Scripts {
		works[file] = !d.f.isTest(file)
	}
	for module, sources := range d.moduleFiles {
		for _, file := range sources {
			if works[file] && !imported[module] && !tested[module] && !seen[file] {
				files = append(files, file)
			}
		}
	}
	return files
}

var scriptFile = regexp.MustCompile(`\.(?:py|[cm]?js|[cm]?ts)$`)

// startsIt tells whether a decorator makes a framework start what it marks: a known one or one of the config's, by its
// last segment, or a known one by its whole path (`tokio::main`), arguments left out either way.
func startsIt(decorator string, annotations map[string]bool) bool {
	name := lastSegment(decorator)
	return entryAnnotations[name] || annotations[name] || entryAnnotations[withoutArguments(decorator)]
}

// withoutArguments is an annotation's name, qualifier kept, without its `@` and arguments.
func withoutArguments(name string) string {
	name = strings.TrimPrefix(strings.TrimSpace(name), "@")
	if i := strings.IndexAny(name, "(<"); i >= 0 {
		name = name[:i]
	}
	return strings.TrimSpace(name)
}

// lastSegment is a type or annotation name without its qualifier, arguments or type arguments.
func lastSegment(name string) string {
	name = withoutArguments(name)
	if i := strings.LastIndexAny(name, ".:"); i >= 0 {
		name = name[i+1:]
	}
	return name
}

func (d *liveness) mode() string {
	if d.cfg.Mode == "" {
		return "auto"
	}
	return d.cfg.Mode
}

func (d *liveness) run() {
	m := d.c.model
	entries := m.Entries
	if entries == nil {
		entries = &model.Entries{}
	}
	matchEntry := config.GlobMatcher(d.cfg.Entry)
	for _, file := range slices.Concat(entries.Files, entries.Loaded) {
		d.entryFiles[file] = true
	}
	for _, file := range d.scripts() {
		d.entryFiles[file] = true
	}
	if d.mode() != "app" {
		for _, file := range entries.Surface {
			d.surface[file] = true
		}
	}
	for _, object := range entries.Objects {
		file, name, _ := strings.Cut(object, "#")
		if d.named[file] == nil {
			d.named[file] = map[string]bool{}
		}
		d.named[file][name] = true
	}
	names := map[string]bool{}
	for _, name := range entries.Names {
		names[name] = true
	}
	d.calledFromAssets, d.started = map[string]bool{}, map[string][]string{}
	for _, name := range entries.Members {
		if class, method, ok := strings.Cut(name, "."); ok {
			d.started[class] = append(d.started[class], method)
		} else {
			d.calledFromAssets[name] = true
		}
	}
	annotations := map[string]bool{}
	for _, name := range d.cfg.Annotations {
		annotations[lastSegment(name)] = true
	}
	baseTypes := map[string]bool{}
	for _, name := range d.cfg.BaseTypes {
		baseTypes[lastSegment(name)] = true
	}
	d.goCommands()
	libraries := d.libraries(entries)
	// A project that hands out a surface is a library for its members: its users call the public members of what it
	// exports.
	d.libs = maps.Clone(libraries)
	for module, files := range d.moduleFiles {
		for _, file := range files {
			if d.surface[file] {
				d.libs[d.projectOf[module]] = true
			}
		}
	}

	// The rest of a file that does not parse is not known: what is left of it counts as used.
	for _, file := range m.Unparsed {
		d.entryFiles[file.File] = true
	}
	d.load(noModule)
	// A Swift file with code at its top level is a program's start: main.swift, or a script compiled alone.
	for module, references := range d.moduleLevel {
		if d.f.languageOf(module) == "swift" {
			for _, reference := range references {
				d.entryFiles[reference.File] = true
			}
		}
	}
	for module, files := range d.moduleFiles {
		for _, file := range files {
			if d.f.isTest(file) {
				continue
			}
			if d.entryFiles[file] || matchEntry(file) {
				d.entryFiles[file] = true
				d.load(module)
			}
			if d.surface[file] || d.named[file] != nil {
				d.load(module)
			}
		}
	}
	for _, item := range d.f.all {
		top := d.f.topOf(item.Key)
		if top == nil || d.f.isTest(item.File) {
			continue
		}
		csharp := d.f.languageOf(item.Module) == "csharp"
		if csharp && d.startedByName(item) {
			d.mark(top)
		}
		for _, decorator := range item.Decorators {
			if startsIt(decorator, annotations) || csharp && csharpEntryAnnotations[lastSegment(decorator)] {
				d.mark(top)
				if item == top {
					d.api[top.Key] = true
				}
			}
		}
	}
	declared := map[string]bool{}
	for _, item := range d.tops {
		declared[d.f.languageOf(item.Module)+":"+item.Name] = true
	}
	for _, item := range d.tops {
		if d.f.isTest(item.File) {
			continue
		}
		language := d.f.languageOf(item.Module)
		switch {
		case d.entryFiles[item.File] || d.surface[item.File]:
			d.mark(item)
			d.api[item.Key] = d.api[item.Key] || d.entryFiles[item.File]
		case d.named[item.File][item.Name] || d.f.inUnparsed(item):
			d.mark(item)
		case language != "" && names[item.Name]:
			d.mark(item)
		case item.Kind == "function" && item.Name == "main" && language != "" && language != "python":
			d.mark(item)
		case language == "go" && (item.Name == "init" || item.Name == "_" || len(item.Decorators) > 0):
			d.mark(item)
		case libraries[d.projectOf[item.Module]] && d.public(item, language):
			d.mark(item)
		}
		for _, super := range item.Supertypes {
			name := lastSegment(super)
			external := !declared[language+":"+name] && (language == "kotlin" || language == "swift")
			if entryBaseTypes[name] || baseTypes[name] || external && externalComponent.MatchString(name) ||
				d.f.namedInUnparsed(language, name) ||
				language == "csharp" && csharpEntryBaseTypes[name] {
				d.mark(item)
			}
		}
	}
	d.drain()
}

// libraries are the project configs read as libraries: by their build files under `auto`, every one under
// `library`, none under `app`.
func (d *liveness) libraries(entries *model.Entries) map[string]bool {
	libraries := map[string]bool{}
	switch d.mode() {
	case "app":
		return libraries
	case "library":
		for _, project := range d.c.model.Projects {
			libraries[project.Config] = true
		}
		return libraries
	}
	for _, config := range slices.Concat(entries.Libraries, d.goLibraries()) {
		libraries[config] = true
	}
	return libraries
}

// public: an item a library's users can reach, by its language's rules.
func (d *liveness) public(item *model.Item, language string) bool {
	switch language {
	case "swift":
		return item.Visibility == "public" || item.Visibility == "open"
	case "kotlin", "rust", "csharp":
		// C#'s `internal` stays inside the assembly, as Kotlin's does inside the module.
		return item.Visibility == "public"
	case "go":
		return item.Exported && d.importable(item)
	case "python":
		return item.Exported
	}
	return false
}

func (d *liveness) mark(item *model.Item) {
	if item == nil || d.alive[item.Key] {
		return
	}
	d.alive[item.Key] = true
	d.queue = append(d.queue, item.Key)
}

func (d *liveness) load(module string) {
	if d.loaded[module] {
		return
	}
	d.loaded[module] = true
	d.modQueue = append(d.modQueue, module)
}

func (d *liveness) drain() {
	for len(d.queue) > 0 || len(d.modQueue) > 0 {
		for len(d.queue) > 0 {
			key := d.queue[0]
			d.queue = d.queue[1:]
			item := d.f.items[key]
			d.load(item.Module)
			for _, reference := range d.out[key] {
				d.mark(d.f.topOf(reference.Target))
			}
			language := d.f.languageOf(item.Module)
			for _, implementer := range d.implementers[language+":"+item.Name] {
				d.mark(implementer)
			}
			for _, variant := range d.variantsOf(item) {
				d.mark(variant)
			}
			for _, value := range d.setOf(item) {
				d.mark(value)
			}
		}
		for len(d.modQueue) > 0 {
			module := d.modQueue[0]
			d.modQueue = d.modQueue[1:]
			for _, reference := range d.moduleLevel[module] {
				d.mark(d.f.topOf(reference.Target))
			}
			language := d.f.languageOf(module)
			if language != "" && language != "python" && language != "go" {
				continue
			}
			surface := d.isSurface(module)
			for _, edge := range d.importsFrom[module] {
				if strings.HasPrefix(edge.To, "package:") {
					continue
				}
				// What an entry or a published package re-exports, types too, is part of what it hands out.
				if edge.Reexport && surface {
					d.markSurface(edge.To, edge.Reexports, map[string]bool{})
				}
				if edge.Kind != "type" {
					d.load(edge.To)
				}
			}
		}
	}
}

// variantsOf are an item and its platform variants: a use of one is a use of them all.
func (d *liveness) variantsOf(item *model.Item) []*model.Item {
	all := d.variants[d.variantGroup(item)]
	if language := d.f.languageOf(item.Module); language != "kotlin" && language != "swift" {
		return all
	}
	// Kotlin and Swift resolve a call to its overload: another one in the same file is not a variant.
	return slices.DeleteFunc(slices.Clone(all), func(variant *model.Item) bool {
		return variant.File == item.File && variant != item
	})
}

// setOf are the values of the closed set an item is a value or the type of: a use of one is a use of them all.
func (d *liveness) setOf(item *model.Item) []*model.Item {
	name := item.Set
	if name == "" {
		name = item.Name
	}
	return d.sets[item.Module+"\x00"+name]
}

func (d *liveness) isSurface(module string) bool {
	for _, file := range d.moduleFiles[module] {
		if d.entryFiles[file] || d.surface[file] {
			return true
		}
	}
	return false
}

// markSurface keeps alive the exports of a module an entry re-exports, and of what it re-exports in turn: the names a
// re-export hands on (`export {a} from`), or all of them (`export *`). A name found nowhere keeps the whole module: a
// renamed or default export the model cannot follow.
func (d *liveness) markSurface(module string, names []string, seen map[string]bool) {
	if len(names) == 0 {
		d.markExports(module, "", seen)
		return
	}
	for _, name := range names {
		if !d.markExports(module, name, seen) {
			d.markExports(module, "", seen)
		}
	}
}

// markExports keeps alive a module's export of a name, or all of them for "", and tells whether it found any.
func (d *liveness) markExports(module, name string, seen map[string]bool) bool {
	key := module + "#" + name
	if found, ok := seen[key]; ok {
		return found
	}
	seen[key] = false
	found := false
	for _, item := range d.byModule[module] {
		if item.Exported && (name == "" || item.Name == name) {
			d.mark(item)
			found = true
		}
	}
	for _, edge := range d.importsFrom[module] {
		if !edge.Reexport || strings.HasPrefix(edge.To, "package:") {
			continue
		}
		switch {
		case name == "":
			d.markSurface(edge.To, edge.Reexports, seen)
		case len(edge.Reexports) == 0:
			// `export *` hands the name on when its module has it.
			found = d.markExports(edge.To, name, seen) || found
		case slices.Contains(edge.Reexports, name):
			d.markSurface(edge.To, []string{name}, seen)
			found = true
		}
	}
	seen[key] = found || name == ""
	return seen[key]
}

// deadItem is a dead candidate and why it is dead.
type deadItem struct {
	item *model.Item
	// tests are the test files that use it; dead the dead code outside every reported unit that uses it.
	tests []string
	dead  []string
	unit  *deadUnit
	// moves is a live Go constant that counts from `iota` below this one: its value changes when this one goes.
	moves string
}

// movedBy is a live constant that counts from `iota` below the item in its group. Every line of the group is counted,
// one that gives a value of its own too.
func (d *liveness) movedBy(item *model.Item) string {
	if !item.Constant || d.f.languageOf(item.Module) != "go" {
		return ""
	}
	for _, other := range d.byModule[item.Module] {
		inGroup := other.Numbered > 0 && other.File == item.File && other.Numbered <= item.Line && item.Line < other.Line
		if inGroup && d.alive[other.Key] {
			return other.Name
		}
	}
	return ""
}

// deadUnit is one thing to delete: a dead item in a file that keeps other, live items, or a whole dead file. Dead
// code reached only through other units is not a unit of its own finding: it goes with the root unit that alone
// keeps it, and is deleted with it.
type deadUnit struct {
	key   string
	file  string
	items []*deadItem
	// whole: every item of the file is dead and the file is no entry: the file goes as one.
	whole bool
	// users are the units whose code uses this one.
	users map[*deadUnit]bool
	// kept are the units this root keeps alone; shared those it keeps with other roots; ring the units that use
	// only each other with it, the root included.
	kept, shared, ring []*deadUnit
	// whoUses names, by user unit, the code there that uses this unit's items, by item key.
	whoUses map[*deadUnit]map[string]*orderedSet
}

func (d *liveness) findings() []Finding {
	f := d.f
	var dead []*deadItem
	aliveFile := map[string]bool{}
	for _, item := range d.tops {
		if d.alive[item.Key] {
			aliveFile[item.File] = true
		}
	}
	index := map[string]*deadItem{}
	byFile := map[string][]*deadItem{}
	for _, item := range d.tops {
		// An extension of a type outside the repository is not a thing of its own to delete, and its members are members.
		if d.alive[item.Key] || !item.Exported || f.isTest(item.File) || f.isTestHelper(item.Module) || item.Name == "" ||
			slices.Contains(item.Decorators, "extension") {
			continue
		}
		entry := &deadItem{item: item, moves: d.movedBy(item)}
		dead = append(dead, entry)
		index[item.Key] = entry
		byFile[item.File] = append(byFile[item.File], entry)
	}
	if len(dead) == 0 {
		return nil
	}

	// Units: a wholly dead file is one, a dead item in a file with live items another.
	var units []*deadUnit
	fileUnit := map[string]*deadUnit{}
	itemUnit := map[string]*deadUnit{}
	for _, entry := range dead {
		file := entry.item.File
		if !aliveFile[file] && !d.entryFiles[file] && d.named[file] == nil {
			unit := fileUnit[file]
			if unit == nil {
				unit = &deadUnit{key: "dead-export:" + file, file: file, whole: true, users: map[*deadUnit]bool{}}
				fileUnit[file] = unit
				units = append(units, unit)
			}
			unit.items = append(unit.items, entry)
			entry.unit = unit
			continue
		}
		// A value and a type of one name (`export const Cfg`, `export interface Cfg`) are one thing to delete.
		key := fmt.Sprintf("dead-export:%s#%s", file, entry.item.Name)
		unit := itemUnit[key]
		if unit == nil {
			unit = &deadUnit{key: key, file: file, users: map[*deadUnit]bool{}}
			itemUnit[key] = unit
			units = append(units, unit)
		}
		unit.items = append(unit.items, entry)
		entry.unit = unit
	}
	// A wholly dead file that holds one name reads as that item, with a note that the file can go.
	for _, unit := range units {
		if unit.whole && len(mergedByName(unit.items)) == 1 {
			unit.key = fmt.Sprintf("dead-export:%s#%s", unit.file, unit.items[0].item.Name)
		}
	}

	// Who uses each dead item: tests, other units, or dead code that belongs to no unit (a private function of a
	// file that keeps live items, module code of a file nothing loads).
	tests := map[string]*orderedSet{}
	orphans := map[string]*orderedSet{}
	add := func(sets map[string]*orderedSet, key, value string) {
		if sets[key] == nil {
			sets[key] = newOrderedSet()
		}
		sets[key].add(value)
	}
	// use counts a reference as a use of target: of the item it names, and of each of its platform variants.
	use := func(reference *model.Reference, target *deadItem) {
		key := target.item.Key
		var from *model.Item
		if reference.From != nil {
			from = f.topOf(*reference.From)
		}
		if from != nil && from.Key == key {
			return
		}
		if reference.Test || f.isTest(reference.File) || f.isTestHelper(reference.Module) {
			add(tests, key, reference.File)
			return
		}
		var user *deadUnit
		switch {
		case from != nil && index[from.Key] != nil:
			user = index[from.Key].unit
		default:
			user = fileUnit[reference.File]
		}
		if user == target.unit {
			return
		}
		who := "module code of " + Show(reference.Module)
		if from != nil {
			who = qualifiedName(from, f.items)
		}
		if user != nil {
			target.unit.users[user] = true
			if target.unit.whoUses == nil {
				target.unit.whoUses = map[*deadUnit]map[string]*orderedSet{}
			}
			if target.unit.whoUses[user] == nil {
				target.unit.whoUses[user] = map[string]*orderedSet{}
			}
			add(target.unit.whoUses[user], key, who)
			return
		}
		add(orphans, key, who)
	}
	for _, reference := range d.c.model.ReferenceList() {
		top := f.topOf(reference.Target)
		if top == nil || index[top.Key] == nil {
			continue
		}
		for _, variant := range d.variantsOf(top) {
			if target := index[variant.Key]; target != nil {
				use(reference, target)
			}
		}
	}
	for _, entry := range dead {
		if set := tests[entry.item.Key]; set != nil {
			entry.tests = set.list
		}
		if set := orphans[entry.item.Key]; set != nil {
			entry.dead = set.list
		}
	}

	roots := deadRoots(units)
	// In a ring of dead code that uses only itself, the root is used — by the rest of the ring.
	for _, unit := range roots {
		for _, other := range unit.ring {
			for _, entry := range unit.items {
				if set := unit.whoUses[other][entry.item.Key]; set != nil && other != unit {
					for _, who := range set.list {
						if !slices.Contains(entry.dead, who) {
							entry.dead = append(entry.dead, who)
						}
					}
				}
			}
		}
	}
	var findings []Finding
	for _, unit := range roots {
		var finding Finding
		if items := mergedByName(unit.items); unit.whole && len(items) >= 2 {
			finding = deadFileFinding(unit.file, items)
		} else {
			finding = deadItemFinding(items[0], unit.whole)
		}
		finding.Key = unit.key
		addKept(&finding, unit)
		findings = append(findings, finding)
	}
	slices.SortStableFunc(findings, func(a, b Finding) int { return textorder.Compare(a.Key, b.Key) })
	return findings
}

// mergedByName joins the items of one name — a value and a type that share it — into one, at the first one's place,
// with the tests and dead code of both.
func mergedByName(items []*deadItem) []*deadItem {
	var merged []*deadItem
	byName := map[string]*deadItem{}
	for _, entry := range items {
		first := byName[entry.item.Name]
		if first == nil {
			copied := *entry
			copied.tests, copied.dead = slices.Clone(entry.tests), slices.Clone(entry.dead)
			byName[entry.item.Name] = &copied
			merged = append(merged, &copied)
			continue
		}
		for _, file := range entry.tests {
			if !slices.Contains(first.tests, file) {
				first.tests = append(first.tests, file)
			}
		}
		for _, who := range entry.dead {
			if !slices.Contains(first.dead, who) {
				first.dead = append(first.dead, who)
			}
		}
	}
	return merged
}

// deadRoots are the units no other unit uses — the dead code to delete first. A ring of units that use only each
// other is one root, at its first unit. Every other unit goes with the roots that reach it: kept by one, it is
// deleted with that root; reached by several, it is listed under each as shared.
func deadRoots(units []*deadUnit) []*deadUnit {
	order := map[*deadUnit]int{}
	for i, unit := range units {
		order[unit] = i
	}
	sorted := func(set map[*deadUnit]bool) []*deadUnit {
		list := make([]*deadUnit, 0, len(set))
		for unit := range set {
			list = append(list, unit)
		}
		slices.SortFunc(list, func(a, b *deadUnit) int { return order[a] - order[b] })
		return list
	}
	// uses: the units a unit's code uses, the reverse of users.
	uses := map[*deadUnit][]*deadUnit{}
	for _, unit := range units {
		for _, user := range sorted(unit.users) {
			uses[user] = append(uses[user], unit)
		}
	}
	// Rings: strongly connected components over uses (Tarjan), so a ring of dead code nobody else uses is a root.
	component := map[*deadUnit]int{}
	var members [][]*deadUnit
	indexOf := map[*deadUnit]int{}
	low := map[*deadUnit]int{}
	onStack := map[*deadUnit]bool{}
	var stack []*deadUnit
	next := 0
	var connect func(unit *deadUnit)
	connect = func(unit *deadUnit) {
		indexOf[unit], low[unit] = next, next
		next++
		stack = append(stack, unit)
		onStack[unit] = true
		for _, used := range uses[unit] {
			if _, seen := indexOf[used]; !seen {
				connect(used)
				low[unit] = min(low[unit], low[used])
			} else if onStack[used] {
				low[unit] = min(low[unit], indexOf[used])
			}
		}
		if low[unit] == indexOf[unit] {
			var ring []*deadUnit
			for {
				top := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				onStack[top] = false
				component[top] = len(members)
				ring = append(ring, top)
				if top == unit {
					break
				}
			}
			slices.SortFunc(ring, func(a, b *deadUnit) int { return order[a] - order[b] })
			members = append(members, ring)
		}
	}
	for _, unit := range units {
		if _, seen := indexOf[unit]; !seen {
			connect(unit)
		}
	}
	// A root component: no unit outside it uses any unit in it.
	isRoot := make([]bool, len(members))
	for i, ring := range members {
		isRoot[i] = true
		for _, unit := range ring {
			for user := range unit.users {
				if component[user] != i {
					isRoot[i] = false
				}
			}
		}
	}
	// reachedBy: for every unit, the root components whose code reaches it.
	reachedBy := map[*deadUnit]map[int]bool{}
	for i, ring := range members {
		if !isRoot[i] {
			continue
		}
		seen := map[*deadUnit]bool{}
		work := append([]*deadUnit(nil), ring...)
		for _, unit := range ring {
			seen[unit] = true
		}
		for len(work) > 0 {
			unit := work[len(work)-1]
			work = work[:len(work)-1]
			for _, used := range uses[unit] {
				if seen[used] || component[used] == i {
					continue
				}
				seen[used] = true
				if reachedBy[used] == nil {
					reachedBy[used] = map[int]bool{}
				}
				reachedBy[used][i] = true
				work = append(work, used)
			}
		}
	}
	var roots []*deadUnit
	for i, ring := range members {
		if isRoot[i] {
			head := ring[0]
			head.kept = append(head.kept, ring[1:]...)
			head.ring = ring
			roots = append(roots, head)
		}
	}
	for _, unit := range units {
		by := reachedBy[unit]
		if len(by) == 0 {
			continue
		}
		for i := range by {
			head := members[i][0]
			if len(by) == 1 {
				head.kept = append(head.kept, unit)
			} else {
				head.shared = append(head.shared, unit)
			}
		}
	}
	slices.SortFunc(roots, func(a, b *deadUnit) int { return order[a] - order[b] })
	return roots
}

// addKept notes on a root's finding the dead code that goes with it, before its help.
func addKept(finding *Finding, unit *deadUnit) {
	var added []Note
	defer func() {
		at := len(finding.Notes)
		for i, existing := range finding.Notes {
			if existing.Kind == "help" {
				at = i
				break
			}
		}
		finding.Notes = slices.Concat(finding.Notes[:at:at], added, finding.Notes[at:])
	}()
	names := func(list []*deadUnit) ([]string, int) {
		var out []string
		count := 0
		for _, kept := range list {
			count += len(kept.items)
			if kept.whole && len(kept.items) >= 2 {
				out = append(out, kept.file)
			} else {
				out = append(out, kept.items[0].item.Name+" ("+kept.file+")")
			}
		}
		return out, count
	}
	if len(unit.kept) > 0 {
		list, count := names(unit.kept)
		added = append(added, note(fmt.Sprintf("only it keeps %d more dead %s: %s — they go with it",
			count, pluralWord(count, "export", "exports"), listed(list, 4))))
		finding.Metric += count
	}
	if len(unit.shared) > 0 {
		list, count := names(unit.shared)
		added = append(added, note(fmt.Sprintf("with other dead code it keeps %d more %s: %s",
			count, pluralWord(count, "export", "exports"), listed(list, 4))))
	}
}

// class is how an item is dead: "unused", "test-only" or "dead-code".
func (e *deadItem) class() string {
	switch {
	case len(e.dead) > 0:
		return "dead-code"
	case len(e.tests) > 0:
		return "test-only"
	}
	return "unused"
}

func deadItemFinding(entry *deadItem, alone bool) Finding {
	item := entry.item
	var notes []Note
	var message string
	switch entry.class() {
	case "dead-code":
		message = fmt.Sprintf("%s is used only by dead code: %s", item.Name, listed(entry.dead, 4))
		if len(entry.tests) > 0 {
			notes = append(notes, note("tests use it too: "+listed(entry.tests, 4)))
		}
	case "test-only":
		message = fmt.Sprintf("%s is used only by tests", item.Name)
		notes = append(notes, note("used by "+listed(entry.tests, 4)))
	default:
		message = fmt.Sprintf("%s is exported but never used", item.Name)
	}
	if alone {
		notes = append(notes, note(fmt.Sprintf("nothing else in %s is used: the file can go", item.File)))
	}
	switch entry.class() {
	case "dead-code":
		notes = append(notes, help("nothing alive reaches the code that uses it: delete them together"), help(entryHelp))
	case "test-only":
		if testHook.MatchString(item.Name) {
			// `resetCacheForTest`: a door into the module's state that only tests open.
			notes = append(notes, help("a test hook in product code: move the state it reaches into a test helper the "+
				"tests import, or test the public path instead"))
		} else {
			notes = append(notes, help("a test does not keep code alive: test the public path that should use it, move "+
				"it into a test helper, or delete it with its tests"))
		}
	default:
		advice := "delete it"
		if entry.moves != "" {
			advice = fmt.Sprintf("put _ in its place: %s after it counts from iota, and has another value once the line is gone", entry.moves)
		}
		notes = append(notes, help(advice), help(entryHelp))
	}
	return Finding{
		Rule:     DeadExport,
		Key:      fmt.Sprintf("dead-export:%s#%s", item.File, item.Name),
		Severity: "warning",
		Message:  message,
		File:     item.File,
		Line:     item.Line,
		Column:   item.Column,
		Notes:    notes,
		Metric:   1,
	}
}

// testHook is the name of an export made for tests: `resetForTest`, `clear_for_testing`, `__setClock`.
var testHook = regexp.MustCompile(`(?i)(?:for_?tests?|for_?testing|_test_only|testonly)$|^__`)

const entryHelp = "if a framework, the platform or a script starts it, list it in rules.dead-export (entry, annotations, " +
	"baseTypes)"

func deadFileFinding(file string, group []*deadItem) Finding {
	slices.SortStableFunc(group, func(a, b *deadItem) int {
		if d := a.item.Line - b.item.Line; d != 0 {
			return d
		}
		return a.item.Column - b.item.Column
	})
	counts := map[string]int{}
	var names []string
	for _, entry := range group {
		names = append(names, entry.item.Name)
		counts[entry.class()]++
	}
	var notes []Note
	for _, entry := range group {
		switch entry.class() {
		case "dead-code":
			notes = append(notes, note(fmt.Sprintf("%s is used only by dead code: %s", entry.item.Name, listed(entry.dead, 4))))
		case "test-only":
			notes = append(notes, note(fmt.Sprintf("%s is used only by tests: %s", entry.item.Name, listed(entry.tests, 4))))
		}
	}
	message := fmt.Sprintf("nothing in %s is used: its %d exports are dead (%s)", file, len(group), listed(names, 6))
	if counts["test-only"] == len(group) {
		// A fixture or a helper only tests use: it belongs with them.
		message = fmt.Sprintf("%s is used only by tests: its %d exports (%s)", file, len(group), listed(names, 6))
		notes = append(notes, help("move it to the tests that use it, or delete it with them"))
	} else {
		notes = append(notes, help("delete the file"), help(entryHelp))
	}
	first := group[0].item
	return Finding{
		Rule:     DeadExport,
		Key:      "dead-export:" + file,
		Severity: "warning",
		Message:  message,
		File:     file,
		Line:     first.Line,
		Column:   first.Column,
		Notes:    notes,
		Metric:   len(group),
	}
}

// GlobWarnings are the dead-export.entry and tests globs that change nothing: one that matches only files the model does
// not read (a file no project holds, an excluded or a generated one), and one that matches no file of the repository;
// and the globs of documents that match none. files are the repository's files.
func GlobWarnings(m *model.Model, cfg config.Config, files []string) []string {
	read := map[string]bool{}
	for _, module := range m.Modules {
		for _, file := range module.Files {
			read[file] = true
		}
	}
	for _, file := range m.Unparsed {
		read[file.File] = true
	}
	var warnings []string
	warn := func(key, what string, globs []string) {
		for _, glob := range globs {
			match := config.GlobMatcher([]string{glob})
			var unread []string
			found := false
			for _, file := range files {
				if !match(file) {
					continue
				}
				if read[file] {
					found = true
					break
				}
				unread = append(unread, file)
			}
			switch {
			case found:
			case len(unread) > 0:
				warnings = append(warnings, fmt.Sprintf("%s %q matches only files shallowlint does not "+
					"read (%s): %s must be a source file of a project, not excluded or generated", key, glob, listed(unread, maxPlaces), what))
			default:
				warnings = append(warnings, fmt.Sprintf("%s %q matches no file", key, glob))
			}
		}
	}
	warn("rules.dead-export.entry", "an entry", cfg.Rules.DeadExport.Entry)
	warn("tests", "a test", cfg.Tests)
	return append(warnings, docGlobWarnings(m.Docs, cfg)...)
}
