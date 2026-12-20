using System.Text.RegularExpressions;
using Microsoft.CodeAnalysis;
using Microsoft.CodeAnalysis.CSharp;
using Microsoft.CodeAnalysis.CSharp.Syntax;

namespace Shallowlint.CSharp;

/// <summary>
/// The ways the code is built, as far as `#if` can tell them apart. Every branch of every condition is compiled in at
/// least one of them, so code for another platform is read like any other; references are the union of all.
/// </summary>
public sealed partial class Defines
{
    /// <summary>More builds than this are not read: the branches left are named in a diagnostic.</summary>
    private const int MaxBuilds = 12;

    private const int MaxSymbols = 12;

    private readonly List<Dictionary<string, bool>> builds = [new()];

    public int Builds => builds.Count;

    /// <summary>Branches no build compiles, as `file:line`; one that no symbols can satisfy (`#if false`) is not among them.</summary>
    public List<string> Unread { get; } = [];

    private sealed record Wanted(ExpressionSyntax Condition, bool Holds);

    /// <summary>Plans the builds that cover the branches of all the files. unity tells the files of Unity assemblies.</summary>
    public static Defines Plan(IEnumerable<(string File, SyntaxTree Tree, bool Unity)> sources)
    {
        var defines = new Defines();
        foreach (var (file, tree, unity) in sources)
            foreach (var (branch, line) in Branches(tree))
                if (!defines.Cover(branch, unity)) defines.Unread.Add($"{file}:{line}");
        return defines;
    }

    /// <summary>Whether a symbol is defined in a build: the first one is the editor of Unity, or .NET's debug build.</summary>
    public bool IsDefined(int build, string symbol, bool unity) =>
        builds[build].TryGetValue(symbol, out var value) ? value : ByDefault(symbol, unity);

    /// <summary>The symbols of a file's conditions that are defined in a build.</summary>
    public IEnumerable<string> Of(SyntaxTree tree, int build, bool unity) =>
        Directives(tree).Select(Condition).OfType<ExpressionSyntax>().SelectMany(Symbols).Distinct().Where(symbol => IsDefined(build, symbol, unity))
            .Order(StringComparer.Ordinal);

    private static bool ByDefault(string symbol, bool unity) => unity
        ? symbol is "UNITY_EDITOR" or "DEBUG" or "TRACE" or "UNITY_INCLUDE_TESTS" or "DEVELOPMENT_BUILD" || UnityVersion().IsMatch(symbol) || Modern().IsMatch(symbol)
        : symbol is "DEBUG" or "TRACE" || Modern().IsMatch(symbol);

    [GeneratedRegex(@"^UNITY_\d")]
    private static partial Regex UnityVersion();

    [GeneratedRegex(@"^(?:NET|NETCOREAPP|NET\d+_\d+(?:_OR_GREATER)?|NETCOREAPP\d_\d_OR_GREATER|NETSTANDARD\d_\d_OR_GREATER)$")]
    private static partial Regex Modern();

    /// <summary>A build is for one platform at most, and its editor runs on one system.</summary>
    private static string? Family(string symbol) => symbol switch
    {
        "UNITY_IOS" or "UNITY_IPHONE" or "UNITY_ANDROID" or "UNITY_WEBGL" or "UNITY_STANDALONE_OSX" or "UNITY_STANDALONE_WIN" or "UNITY_STANDALONE_LINUX"
            or "UNITY_TVOS" or "UNITY_VISIONOS" or "UNITY_WSA" or "UNITY_PS4" or "UNITY_PS5" or "UNITY_SWITCH" or "UNITY_XBOXONE" or "UNITY_GAMECORE" => "platform",
        "UNITY_EDITOR_OSX" or "UNITY_EDITOR_WIN" or "UNITY_EDITOR_LINUX" => "editor",
        _ => null,
    };

    private bool Cover(List<Wanted> branch, bool unity)
    {
        var symbols = branch.SelectMany(wanted => Symbols(wanted.Condition)).Distinct().ToList();
        for (var build = 0; build < builds.Count; build++)
            if (Holds(branch, symbol => IsDefined(build, symbol, unity))) return true;
        if (symbols.Count > MaxSymbols) return false;
        // The assignments that satisfy the branch, the one nearest to the first build first.
        var satisfying = Enumerable.Range(0, 1 << symbols.Count)
            .Select(bits => symbols.Select((symbol, i) => (symbol, value: (bits >> i & 1) == 1 != ByDefault(symbol, unity))).ToDictionary(pair => pair.symbol, pair => pair.value))
            .Where(assignment => Holds(branch, symbol => assignment[symbol]) && OnePerFamily(assignment))
            .OrderBy(assignment => assignment.Count(pair => pair.Value != ByDefault(pair.Key, unity)))
            .ThenBy(assignment => string.Join(' ', assignment.Where(pair => pair.Value).Select(pair => pair.Key)), StringComparer.Ordinal).ToList();
        if (satisfying.Count == 0) return true;
        foreach (var build in builds.Skip(1))
            foreach (var assignment in satisfying)
                if (assignment.All(pair => !build.TryGetValue(pair.Key, out var value) || value == pair.Value)
                    && OnePerFamily(build.Concat(assignment.Where(pair => !build.ContainsKey(pair.Key)))))
                {
                    foreach (var (symbol, value) in assignment) build[symbol] = value;
                    return true;
                }
        if (builds.Count == MaxBuilds) return false;
        builds.Add(satisfying[0]);
        return true;
    }

    private static bool OnePerFamily(IEnumerable<KeyValuePair<string, bool>> assignment) =>
        assignment.Where(pair => pair.Value && Family(pair.Key) is not null).GroupBy(pair => Family(pair.Key)).All(family => family.Count() == 1);

    private static bool Holds(List<Wanted> branch, Func<string, bool> defined) =>
        branch.All(wanted => Evaluate(wanted.Condition, defined) == wanted.Holds);

    private static bool Evaluate(ExpressionSyntax condition, Func<string, bool> defined) => condition switch
    {
        IdentifierNameSyntax name => defined(name.Identifier.ValueText),
        LiteralExpressionSyntax literal => literal.IsKind(SyntaxKind.TrueLiteralExpression),
        ParenthesizedExpressionSyntax inner => Evaluate(inner.Expression, defined),
        PrefixUnaryExpressionSyntax not => !Evaluate(not.Operand, defined),
        BinaryExpressionSyntax binary => binary.Kind() switch
        {
            SyntaxKind.LogicalAndExpression => Evaluate(binary.Left, defined) && Evaluate(binary.Right, defined),
            SyntaxKind.LogicalOrExpression => Evaluate(binary.Left, defined) || Evaluate(binary.Right, defined),
            SyntaxKind.NotEqualsExpression => Evaluate(binary.Left, defined) != Evaluate(binary.Right, defined),
            _ => Evaluate(binary.Left, defined) == Evaluate(binary.Right, defined),
        },
        _ => false,
    };

    private static IEnumerable<string> Symbols(ExpressionSyntax condition) =>
        condition.DescendantNodesAndSelf().OfType<IdentifierNameSyntax>().Select(name => name.Identifier.ValueText);

    private static ExpressionSyntax? Condition(DirectiveTriviaSyntax directive) => (directive as ConditionalDirectiveTriviaSyntax)?.Condition;

    private static IEnumerable<DirectiveTriviaSyntax> Directives(SyntaxTree tree)
    {
        if (!tree.GetRoot().ContainsDirectives) yield break;
        for (var directive = tree.GetRoot().GetFirstDirective(); directive is not null; directive = directive.GetNextDirective()) yield return directive;
    }

    /// <summary>Every branch of a file's `#if`s: what must hold for its text to be compiled, the `#if`s around it included.</summary>
    private static IEnumerable<(List<Wanted> Branch, int Line)> Branches(SyntaxTree tree)
    {
        // For each open `#if`: the conditions of the branches before the current one, and the current one's.
        var open = new Stack<List<Wanted>>();
        foreach (var directive in Directives(tree))
        {
            switch (directive)
            {
                case IfDirectiveTriviaSyntax start:
                    open.Push([new Wanted(start.Condition, true)]);
                    break;
                case ElifDirectiveTriviaSyntax next when open.Count > 0:
                    Refuse(open.Peek());
                    open.Peek().Add(new Wanted(next.Condition, true));
                    break;
                case ElseDirectiveTriviaSyntax when open.Count > 0:
                    Refuse(open.Peek());
                    break;
                case EndIfDirectiveTriviaSyntax when open.Count > 0:
                    open.Pop();
                    continue;
                default:
                    continue;
            }
            yield return (open.SelectMany(wanted => wanted).ToList(), directive.GetLocation().GetLineSpan().StartLinePosition.Line + 1);
        }

        static void Refuse(List<Wanted> branches) => branches[^1] = branches[^1] with { Holds = false };
    }
}
