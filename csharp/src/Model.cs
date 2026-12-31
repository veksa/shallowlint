using System.Text.Encodings.Web;
using System.Text.Json;

namespace Shallowlint.CSharp;

/// <summary>A declaration a caller can name; the fields are those of the frontend protocol.</summary>
public sealed record Item(string Key, string Name, string Kind, string File, int Line, int Column)
{
    public string Module { get; set; } = "";
    public string? Parent { get; init; }
    public bool Exported { get; init; }
    public string Visibility { get; init; } = "public";
    public bool Static { get; init; }
    public bool Readonly { get; init; }
    public IReadOnlyList<string> Decorators { get; init; } = [];
    public bool ConstructorLogic { get; init; }
    public bool Constant { get; init; }
    public string? Extends { get; init; }
    public bool Abstract { get; init; }
    public bool DataShape { get; init; }
    public IReadOnlyList<string> Supertypes { get; init; } = [];
    public bool Implements { get; set; }
}

public enum Access { Type, Read, Call, Write, Mutate }

public sealed record Reference(string Target, string? From, string File, int Line, int Column, Access Access)
{
    public bool InFunction { get; init; }
    public bool InDecorator { get; init; }
    public bool OnLocal { get; init; }
    public bool HandedOver { get; init; }
    public bool Owned { get; init; }
    public bool Subclass { get; init; }
}

public sealed record Edge(string From, string To, string Kind, string Specifier, string File, int Line);

public sealed record Module(string Id, string? Parent, string Project, IReadOnlyList<string> Files);

public sealed record ProjectSummary(string Config, string Dir, int Files);

/// <summary>What the frontend read, written as one JSON object of the frontend protocol, version 1.</summary>
public sealed class Model
{
    public required IReadOnlyList<ProjectSummary> Projects { get; init; }
    public required IReadOnlyList<Module> Modules { get; init; }
    public required IReadOnlyList<Item> Items { get; init; }
    public required IReadOnlyList<Reference> References { get; init; }
    public required IReadOnlyList<Edge> Edges { get; init; }
    public required IReadOnlyList<string> Diagnostics { get; init; }
    public required IReadOnlyList<string> UnresolvedNames { get; init; }
    public required IReadOnlyList<string> Tests { get; init; }

    /// <summary>The files left out as generated, with the reason.</summary>
    public IReadOnlyList<(string File, string Reason)> Generated { get; init; } = [];

    /// <summary>The keys of the items those files use.</summary>
    public IReadOnlyList<string> LeftOutUses { get; init; } = [];

    public void Write(Stream output, string frontend)
    {
        using var json = new Utf8JsonWriter(output, new JsonWriterOptions
        {
            Encoder = JavaScriptEncoder.UnsafeRelaxedJsonEscaping,
            SkipValidation = true,
        });
        json.WriteStartObject();
        json.WriteNumber("protocol", 1);
        json.WriteString("frontend", frontend);
        json.WriteString("backend", "roslyn");
        Array(json, "projects", Projects, project =>
        {
            json.WriteString("config", project.Config);
            json.WriteString("dir", project.Dir);
            json.WriteNumber("files", project.Files);
        });
        Array(json, "modules", Modules, module =>
        {
            json.WriteString("id", module.Id);
            json.WriteString("parent", module.Parent);
            Strings(json, "files", module.Files);
            json.WriteString("project", module.Project);
        });
        Array(json, "items", Items, item => Write(json, item));
        Array(json, "references", References, reference => Write(json, reference));
        Array(json, "imports", Edges, edge =>
        {
            json.WriteString("from", edge.From);
            json.WriteString("to", edge.To);
            json.WriteString("kind", edge.Kind);
            json.WriteBoolean("reexport", false);
            json.WriteString("specifier", edge.Specifier);
            json.WriteString("file", edge.File);
            json.WriteNumber("line", edge.Line);
        });
        Strings(json, "diagnostics", Diagnostics);
        if (UnresolvedNames.Count > 0) Strings(json, "unresolvedNames", UnresolvedNames);
        if (Tests.Count > 0) Strings(json, "tests", Tests);
        if (Generated.Count > 0)
        {
            json.WriteStartObject("generated");
            foreach (var (file, reason) in Generated) json.WriteString(file, reason);
            json.WriteEndObject();
        }
        if (LeftOutUses.Count > 0) Array(json, "leftOutUses", LeftOutUses, target => json.WriteString("target", target));
        json.WriteEndObject();
    }

    private static void Write(Utf8JsonWriter json, Item item)
    {
        json.WriteString("key", item.Key);
        json.WriteString("name", item.Name);
        json.WriteString("kind", item.Kind);
        json.WriteString("module", item.Module);
        json.WriteString("file", item.File);
        json.WriteNumber("line", item.Line);
        json.WriteNumber("column", item.Column);
        json.WriteString("parent", item.Parent);
        json.WriteBoolean("exported", item.Exported);
        json.WriteString("visibility", item.Visibility);
        json.WriteBoolean("static", item.Static);
        json.WriteBoolean("readonly", item.Readonly);
        Strings(json, "decorators", item.Decorators);
        json.WriteNull("forwardsTo");
        json.WriteBoolean("constructorLogic", item.ConstructorLogic);
        json.WriteBoolean("constant", item.Constant);
        json.WriteString("extends", item.Extends);
        if (item.Abstract) json.WriteBoolean("abstract", true);
        if (item.DataShape) json.WriteBoolean("dataShape", true);
        if (item.Supertypes.Count > 0) Strings(json, "supertypes", item.Supertypes);
        if (item.Implements) json.WriteBoolean("implements", true);
    }

    private void Write(Utf8JsonWriter json, Reference reference)
    {
        json.WriteString("target", reference.Target);
        json.WriteString("from", reference.From);
        json.WriteString("module", moduleOf[reference.File]);
        json.WriteString("file", reference.File);
        json.WriteNumber("line", reference.Line);
        json.WriteNumber("column", reference.Column);
        json.WriteString("access", reference.Access.ToString().ToLowerInvariant());
        json.WriteBoolean("inFunction", reference.InFunction);
        json.WriteBoolean("inDecorator", reference.InDecorator);
        json.WriteBoolean("onLocal", reference.OnLocal);
        json.WriteBoolean("jsx", false);
        json.WriteBoolean("handedOver", reference.HandedOver);
        if (reference.Owned) json.WriteBoolean("owned", true);
        if (reference.Subclass) json.WriteBoolean("subclass", true);
    }

    private Dictionary<string, string> moduleOf =>
        field ??= Modules.SelectMany(module => module.Files.Select(file => (file, module.Id))).ToDictionary(pair => pair.file, pair => pair.Id);

    private static void Array<T>(Utf8JsonWriter json, string name, IEnumerable<T> values, Action<T> write)
    {
        json.WriteStartArray(name);
        foreach (var value in values)
        {
            json.WriteStartObject();
            write(value);
            json.WriteEndObject();
        }
        json.WriteEndArray();
    }

    private static void Strings(Utf8JsonWriter json, string name, IEnumerable<string> values)
    {
        json.WriteStartArray(name);
        foreach (var value in values) json.WriteStringValue(value);
        json.WriteEndArray();
    }
}
