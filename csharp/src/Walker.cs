using Microsoft.CodeAnalysis;
using Microsoft.CodeAnalysis.CSharp;
using Microsoft.CodeAnalysis.CSharp.Syntax;

namespace Shallowlint.CSharp;

/// <summary>What a walk reads of the declarations of the repository, and where it records what it finds.</summary>
public interface IDeclarations
{
    /// <summary>The key of a declaration of the repository; null for one outside it.</summary>
    string? KeyOf(ISymbol symbol);

    /// <summary>The item of a key: null for a declaration the model has no item for (an operator, a constructor).</summary>
    Item? ItemAt(string key);

    void Add(Reference reference);

    /// <summary>A name the walk could not bind: a member of the repository it may stand for.</summary>
    void Unresolved(string file, string name);

    /// <summary>A namespace the file imports.</summary>
    void Using(string file, string name);
}

/// <summary>
/// Walks one file and records every reference to an item of the repository: who refers (the innermost item around),
/// how (a type, a read, a call, a write, a change in place) and whether it runs only later, inside a function. A
/// static initializer and a constructor's parameter types run when the type is first used or built: not later.
/// </summary>
public sealed class Walker(IDeclarations model, SemanticModel semantic, string file) : CSharpSyntaxWalker
{
    private readonly Stack<string?> owners = new();
    private readonly Stack<INamedTypeSymbol> types = new();
    private int functionDepth;
    private int decoratorDepth;
    private int injecting;
    /// <summary>Type arguments of a call that builds the type: `AddComponent&lt;Spinner&gt;()`.</summary>
    private readonly HashSet<SyntaxNode> building = [];

    private string? From => owners.FirstOrDefault(owner => owner is not null);

    private void Within(SyntaxNode node, Action body)
    {
        var symbol = semantic.GetDeclaredSymbol(node);
        // A declaration that is no item (an explicit interface implementation, an operator) counts as the type around it.
        var key = symbol is null ? null : model.KeyOf(Normal(symbol) ?? symbol);
        owners.Push(key is not null && model.ItemAt(key) is not null ? key : null);
        var type = symbol as INamedTypeSymbol;
        if (type is not null) types.Push(type);
        body();
        if (type is not null) types.Pop();
        owners.Pop();
    }

    private void InFunction(Action body)
    {
        functionDepth++;
        body();
        functionDepth--;
    }

    private void Eager(Action body)
    {
        var depth = functionDepth;
        functionDepth = 0;
        body();
        functionDepth = depth;
    }

    // ------------------------------------------------------------------ declarations

    public override void VisitUsingDirective(UsingDirectiveSyntax node)
    {
        if (node.StaticKeyword.IsKind(SyntaxKind.None) && node.Alias is null && node.NamespaceOrType is { } name)
            model.Using(file, name.ToString().Replace("global::", ""));
    }

    public override void VisitFileScopedNamespaceDeclaration(FileScopedNamespaceDeclarationSyntax node) => VisitMembers(node);

    public override void VisitNamespaceDeclaration(NamespaceDeclarationSyntax node) => VisitMembers(node);

    private void VisitMembers(BaseNamespaceDeclarationSyntax node)
    {
        foreach (var directive in node.Usings) Visit(directive);
        foreach (var member in node.Members) Visit(member);
    }

    public override void VisitClassDeclaration(ClassDeclarationSyntax node) => Within(node, () => VisitType(node));
    public override void VisitStructDeclaration(StructDeclarationSyntax node) => Within(node, () => VisitType(node));
    public override void VisitRecordDeclaration(RecordDeclarationSyntax node) => Within(node, () => VisitType(node));
    public override void VisitInterfaceDeclaration(InterfaceDeclarationSyntax node) => Within(node, () => VisitType(node));
    public override void VisitEnumDeclaration(EnumDeclarationSyntax node) => Within(node, () => base.VisitEnumDeclaration(node));
    public override void VisitDelegateDeclaration(DelegateDeclarationSyntax node) => Within(node, () => base.VisitDelegateDeclaration(node));

    public override void VisitExtensionBlockDeclaration(ExtensionBlockDeclarationSyntax node)
    {
        owners.Push(null);
        base.VisitExtensionBlockDeclaration(node);
        owners.Pop();
    }

    private void VisitType(TypeDeclarationSyntax node)
    {
        foreach (var list in node.AttributeLists) Visit(list);
        if (node.TypeParameterList is not null) Visit(node.TypeParameterList);
        // A primary constructor's parameters are what the type needs to be built.
        if (node.ParameterList is not null) Inject(() => Visit(node.ParameterList));
        if (node.BaseList is not null) Visit(node.BaseList);
        foreach (var clause in node.ConstraintClauses) Visit(clause);
        foreach (var member in node.Members) Visit(member);
    }

    private void Inject(Action body)
    {
        injecting++;
        Eager(body);
        injecting--;
    }

    public override void VisitMethodDeclaration(MethodDeclarationSyntax node) => Within(node, () => VisitFunction(node));
    public override void VisitOperatorDeclaration(OperatorDeclarationSyntax node) => VisitFunction(node);
    public override void VisitConversionOperatorDeclaration(ConversionOperatorDeclarationSyntax node) => VisitFunction(node);
    public override void VisitDestructorDeclaration(DestructorDeclarationSyntax node) => VisitFunction(node);

    public override void VisitConstructorDeclaration(ConstructorDeclarationSyntax node)
    {
        foreach (var list in node.AttributeLists) Visit(list);
        if (node.Modifiers.Any(SyntaxKind.StaticKeyword))
        {
            // A static constructor runs when the type is first used, as static initializers do.
            Eager(() => VisitBody(node));
            return;
        }
        Inject(() => Visit(node.ParameterList));
        InFunction(() =>
        {
            if (node.Initializer is not null) Visit(node.Initializer.ArgumentList);
            VisitBody(node);
        });
    }

    private void VisitFunction(BaseMethodDeclarationSyntax node)
    {
        foreach (var list in node.AttributeLists) Visit(list);
        if (node is MethodDeclarationSyntax method)
        {
            Visit(method.ReturnType);
            if (method.ExplicitInterfaceSpecifier is not null) Visit(method.ExplicitInterfaceSpecifier);
            if (method.TypeParameterList is not null) Visit(method.TypeParameterList);
            foreach (var clause in method.ConstraintClauses) Visit(clause);
        }
        if (node is OperatorDeclarationSyntax op) Visit(op.ReturnType);
        if (node is ConversionOperatorDeclarationSyntax conversion) Visit(conversion.Type);
        Visit(node.ParameterList);
        InFunction(() => VisitBody(node));
    }

    private void VisitBody(BaseMethodDeclarationSyntax node)
    {
        if (node.Body is not null) Visit(node.Body);
        if (node.ExpressionBody is not null) Visit(node.ExpressionBody);
    }

    public override void VisitPropertyDeclaration(PropertyDeclarationSyntax node) => Within(node, () =>
    {
        foreach (var list in node.AttributeLists) Visit(list);
        Visit(node.Type);
        if (node.ExplicitInterfaceSpecifier is not null) Visit(node.ExplicitInterfaceSpecifier);
        InFunction(() =>
        {
            if (node.AccessorList is not null) Visit(node.AccessorList);
            if (node.ExpressionBody is not null) Visit(node.ExpressionBody);
        });
        if (node.Initializer is not null) Initializer(node.Modifiers, () => Visit(node.Initializer));
    });

    public override void VisitIndexerDeclaration(IndexerDeclarationSyntax node)
    {
        foreach (var list in node.AttributeLists) Visit(list);
        Visit(node.Type);
        Visit(node.ParameterList);
        InFunction(() =>
        {
            if (node.AccessorList is not null) Visit(node.AccessorList);
            if (node.ExpressionBody is not null) Visit(node.ExpressionBody);
        });
    }

    public override void VisitEventDeclaration(EventDeclarationSyntax node) => Within(node, () =>
    {
        foreach (var list in node.AttributeLists) Visit(list);
        Visit(node.Type);
        InFunction(() =>
        {
            if (node.AccessorList is not null) Visit(node.AccessorList);
        });
    });

    public override void VisitFieldDeclaration(FieldDeclarationSyntax node) => VisitVariables(node);

    public override void VisitEventFieldDeclaration(EventFieldDeclarationSyntax node) => VisitVariables(node);

    private void VisitVariables(BaseFieldDeclarationSyntax node)
    {
        foreach (var list in node.AttributeLists) Visit(list);
        foreach (var variable in node.Declaration.Variables)
        {
            Within(variable, () =>
            {
                Visit(node.Declaration.Type);
                if (variable.Initializer is not null) Initializer(node.Modifiers, () => Visit(variable.Initializer));
            });
        }
    }

    /// <summary>A static initializer runs when the type is first used; an instance one when an instance is built, later.</summary>
    private void Initializer(SyntaxTokenList modifiers, Action body)
    {
        if (modifiers.Any(SyntaxKind.StaticKeyword) || modifiers.Any(SyntaxKind.ConstKeyword)) Eager(body);
        else InFunction(body);
    }

    public override void VisitEnumMemberDeclaration(EnumMemberDeclarationSyntax node) => Within(node, () => base.VisitEnumMemberDeclaration(node));

    public override void VisitAttributeList(AttributeListSyntax node)
    {
        decoratorDepth++;
        base.VisitAttributeList(node);
        decoratorDepth--;
    }

    public override void VisitLocalFunctionStatement(LocalFunctionStatementSyntax node) => InFunction(() => base.VisitLocalFunctionStatement(node));

    public override void VisitParenthesizedLambdaExpression(ParenthesizedLambdaExpressionSyntax node) => InFunction(() => base.VisitParenthesizedLambdaExpression(node));

    public override void VisitSimpleLambdaExpression(SimpleLambdaExpressionSyntax node) => InFunction(() => base.VisitSimpleLambdaExpression(node));

    public override void VisitAnonymousMethodExpression(AnonymousMethodExpressionSyntax node) => InFunction(() => base.VisitAnonymousMethodExpression(node));

    public override void VisitAccessorDeclaration(AccessorDeclarationSyntax node) => InFunction(() => base.VisitAccessorDeclaration(node));

    // ------------------------------------------------------------------ uses

    public override void VisitInvocationExpression(InvocationExpressionSyntax node)
    {
        // `AddComponent<Spinner>()`, `CreateInstance<Spinner>()`: the call builds its type argument.
        if (node.Expression is MemberAccessExpressionSyntax { Name: GenericNameSyntax generic } && Builders.Contains(generic.Identifier.ValueText) ||
            node.Expression is GenericNameSyntax bare && Builders.Contains(bare.Identifier.ValueText))
        {
            var name = node.Expression as GenericNameSyntax ?? (GenericNameSyntax)((MemberAccessExpressionSyntax)node.Expression).Name;
            foreach (var argument in name.TypeArgumentList.Arguments) building.Add(argument);
        }
        // `nameof(Spinner.Spin)` names a member to be found by its name: a read that hands it on.
        base.VisitInvocationExpression(node);
    }

    private static readonly HashSet<string> Builders = ["AddComponent", "CreateInstance", "GetOrAddComponent"];

    public override void VisitImplicitObjectCreationExpression(ImplicitObjectCreationExpressionSyntax node)
    {
        if (semantic.GetSymbolInfo(node).Symbol is IMethodSymbol { ContainingType: var type } && Normal(type) is { } target && model.KeyOf(target) is { } key)
            Emit(key, node.NewKeyword, Access.Call);
        base.VisitImplicitObjectCreationExpression(node);
    }

    public override void VisitForEachStatement(ForEachStatementSyntax node)
    {
        var info = semantic.GetForEachStatementInfo(node);
        foreach (var member in new ISymbol?[] { info.GetEnumeratorMethod, info.MoveNextMethod, info.CurrentProperty })
            if (member is not null && Normal(member) is { } target && model.KeyOf(target) is { } key) Emit(key, node.ForEachKeyword, Access.Call);
        base.VisitForEachStatement(node);
    }

    public override void VisitIdentifierName(IdentifierNameSyntax node)
    {
        if (!node.IsVar) Name(node);
    }

    public override void VisitGenericName(GenericNameSyntax node)
    {
        Name(node);
        base.VisitGenericName(node);
    }

    private void Name(SimpleNameSyntax node)
    {
        if (node.Parent is NameColonSyntax or UsingDirectiveSyntax || node.Parent is QualifiedNameSyntax { Parent: UsingDirectiveSyntax or BaseNamespaceDeclarationSyntax }) return;
        var info = semantic.GetSymbolInfo(node);
        var symbols = info.Symbol is { } symbol ? [symbol] : info.CandidateSymbols;
        if (symbols.Length == 0)
        {
            if (IsMemberName(node) || types.Count > 0 && types.Peek().BaseType is { TypeKind: TypeKind.Error }) model.Unresolved(file, node.Identifier.ValueText);
            return;
        }
        var seen = new HashSet<string>();
        foreach (var candidate in symbols)
        {
            if (Normal(candidate) is not { } target || model.KeyOf(target) is not { } key || !seen.Add(key)) continue;
            if (model.ItemAt(key) is null) continue;
            var use = Classify(node, target);
            Emit(key, node.Identifier, use.Access, use.OnLocal, use.Owned, use.HandedOver, Subclass(target), Constant(target));
        }
    }

    private static bool IsMemberName(SimpleNameSyntax node) =>
        node.Parent is MemberAccessExpressionSyntax access && access.Name == node || node.Parent is MemberBindingExpressionSyntax;

    /// <summary>The declaration a symbol stands for in the model: a constructor its type, a reduced extension call its method.</summary>
    private static ISymbol? Normal(ISymbol symbol)
    {
        switch (symbol)
        {
            case IAliasSymbol alias:
                return Normal(alias.Target);
            case IMethodSymbol method:
                if (method.MethodKind is MethodKind.Constructor) return method.ContainingType.OriginalDefinition;
                if (method.MethodKind is MethodKind.PropertyGet or MethodKind.PropertySet or MethodKind.EventAdd or MethodKind.EventRemove)
                    return method.AssociatedSymbol is { } associated ? Normal(associated) : null;
                if (method.MethodKind is not (MethodKind.Ordinary or MethodKind.ReducedExtension)) return null;
                method = method.ReducedFrom ?? method;
                method = method.OriginalDefinition;
                return method.PartialDefinitionPart ?? method;
            case IPropertySymbol property:
                return property.IsIndexer ? null : property.OriginalDefinition;
            case IFieldSymbol field:
                if (field.AssociatedSymbol is { } owner) return Normal(owner);
                return field.CorrespondingTupleField is not null && !SymbolEqualityComparer.Default.Equals(field.CorrespondingTupleField, field) ? null : field.OriginalDefinition;
            case IEventSymbol @event:
                return @event.OriginalDefinition;
            case INamedTypeSymbol type:
                return type.IsTupleType || type.IsAnonymousType ? null : type.OriginalDefinition;
            default:
                return null;
        }
    }

    private readonly record struct Use(Access Access, bool OnLocal = false, bool Owned = false, bool HandedOver = false);

    private Use Classify(SimpleNameSyntax node, ISymbol target)
    {
        ExpressionSyntax expression = node;
        if (node.Parent is MemberAccessExpressionSyntax access && access.Name == node) expression = access;
        else if (node.Parent is MemberBindingExpressionSyntax binding) expression = binding;
        else if (node.Parent is QualifiedNameSyntax qualified && qualified.Right == node) expression = qualified;
        while (expression.Parent is ParenthesizedExpressionSyntax or PostfixUnaryExpressionSyntax { RawKind: (int)SyntaxKind.SuppressNullableWarningExpression })
            expression = (ExpressionSyntax)expression.Parent;
        var parent = expression.Parent;
        if (InNameof(expression)) return new Use(Access.Read, HandedOver: true);
        switch (target)
        {
            case INamedTypeSymbol:
                if (parent is ObjectCreationExpressionSyntax creation && creation.Type == expression || building.Contains(expression)) return new Use(Access.Call);
                if (parent is MemberAccessExpressionSyntax receiver && receiver.Expression == expression) return new Use(Access.Read);
                if (parent is TypeOfExpressionSyntax) return new Use(Access.Read, HandedOver: true);
                if (parent is AttributeSyntax) return new Use(Access.Read);
                // A service handed to the constructor is needed to build the type; a value (an enum, a struct, a
                // delegate) handed in is only data.
                return new Use(injecting > 0 && target is INamedTypeSymbol { TypeKind: TypeKind.Class or TypeKind.Interface } ? Access.Read : Access.Type);
            case IMethodSymbol:
                if (Invoked(expression)) return new Use(Access.Call);
                return new Use(Access.Read, HandedOver: true);
            case IEventSymbol:
                return new Use(Access.Read);
        }
        if (Initialized(node)) return new Use(Access.Write, Owned: true);
        var local = OnLocal(expression);
        if (Written(expression)) return new Use(Access.Write, local, Owned(expression));
        if (Mutated(expression, target)) return new Use(Access.Mutate, local, Owned(expression));
        return new Use(Access.Read, local);
    }

    private static bool InNameof(SyntaxNode node) => node.Ancestors().TakeWhile(ancestor => ancestor is ExpressionSyntax or ArgumentSyntax or ArgumentListSyntax)
        .Any(ancestor => ancestor is InvocationExpressionSyntax { Expression: IdentifierNameSyntax { Identifier.ValueText: "nameof" } });

    private static bool Invoked(ExpressionSyntax expression) =>
        expression.Parent is InvocationExpressionSyntax invocation && invocation.Expression == expression;

    /// <summary>A member set in an object or `with` initializer: building the value, not changing someone's.</summary>
    private static bool Initialized(SimpleNameSyntax node) =>
        node.Parent is AssignmentExpressionSyntax assignment && assignment.Left == node &&
        assignment.Parent is InitializerExpressionSyntax { RawKind: (int)SyntaxKind.ObjectInitializerExpression or (int)SyntaxKind.WithInitializerExpression };

    private static bool Written(ExpressionSyntax expression)
    {
        var parent = expression.Parent;
        return parent switch
        {
            AssignmentExpressionSyntax assignment => assignment.Left == expression,
            PrefixUnaryExpressionSyntax unary => unary.IsKind(SyntaxKind.PreIncrementExpression) || unary.IsKind(SyntaxKind.PreDecrementExpression),
            PostfixUnaryExpressionSyntax unary => unary.IsKind(SyntaxKind.PostIncrementExpression) || unary.IsKind(SyntaxKind.PostDecrementExpression),
            // `Fill(out a.x)`, and `(a.x, b.y) = …`: each element of the tuple on the left, nested ones too.
            ArgumentSyntax argument => argument.RefKindKeyword.IsKind(SyntaxKind.RefKeyword) || argument.RefKindKeyword.IsKind(SyntaxKind.OutKeyword) ||
                Deconstructed(argument),
            _ => false,
        };
    }

    private static bool Deconstructed(ArgumentSyntax argument)
    {
        SyntaxNode node = argument;
        while (node.Parent is TupleExpressionSyntax tuple)
        {
            if (tuple.Parent is AssignmentExpressionSyntax assignment) return assignment.Left == tuple;
            if (tuple.Parent is not ArgumentSyntax outer) return false;
            node = outer;
        }
        return false;
    }

    /// <summary>Changed in place: an element written, a collection's mutating call, or a field of a struct written through it.</summary>
    private bool Mutated(ExpressionSyntax expression, ISymbol target)
    {
        var parent = expression.Parent;
        if (parent is ElementAccessExpressionSyntax element && element.Expression == expression)
            return Written(element) || Mutated(element, target);
        if (parent is MemberAccessExpressionSyntax access && access.Expression == expression)
        {
            if (Invoked(access)) return Mutator(access.Name);
            var type = (target as IFieldSymbol)?.Type ?? (target as IPropertySymbol)?.Type;
            return type is { IsValueType: true } && (Written(access) || access.Parent is MemberAccessExpressionSyntax && Mutated(access, target));
        }
        if (parent is ConditionalAccessExpressionSyntax conditional && conditional.Expression == expression &&
            conditional.WhenNotNull is InvocationExpressionSyntax { Expression: MemberBindingExpressionSyntax binding })
            return Mutator(binding.Name);
        return false;
    }

    /// <summary>A call into the standard library that changes its receiver: a collection's `Add`, a builder's `Append`.</summary>
    private bool Mutator(SimpleNameSyntax name)
    {
        if (semantic.GetSymbolInfo(name).Symbol is not IMethodSymbol { IsStatic: false } method) return false;
        var space = method.ContainingNamespace?.ToDisplayString() ?? "";
        if (method.ContainingType.Name == "StringBuilder") return method.Name is "Append" or "AppendLine" or "AppendFormat" or "Insert" or "Remove" or "Replace" or "Clear";
        return space.StartsWith("System.Collections", StringComparison.Ordinal) && CollectionMutators.Contains(method.Name);
    }

    private static readonly HashSet<string> CollectionMutators =
    [
        "Add", "AddRange", "AddFirst", "AddLast", "Insert", "InsertRange", "Remove", "RemoveAt", "RemoveAll", "RemoveRange", "RemoveWhere",
        "RemoveFirst", "RemoveLast", "Clear", "Sort", "Reverse", "Push", "Pop", "Enqueue", "Dequeue", "TryAdd", "TryRemove", "TryDequeue",
        "TryPop", "TryUpdate", "AddOrUpdate", "GetOrAdd", "UnionWith", "IntersectWith", "ExceptWith", "SymmetricExceptWith", "Set",
        "TrimExcess", "EnsureCapacity", "CopyTo",
    ];

    private bool OnLocal(ExpressionSyntax expression) => Receiver(expression) is { } receiver && semantic.GetSymbolInfo(receiver).Symbol is ILocalSymbol;

    private static ExpressionSyntax? Receiver(ExpressionSyntax expression)
    {
        var receiver = (expression as MemberAccessExpressionSyntax)?.Expression;
        while (receiver is ParenthesizedExpressionSyntax parenthesized) receiver = parenthesized.Expression;
        return receiver;
    }

    /// <summary>
    /// The value the access lands on is the function's own: a struct it holds by value (a local or a parameter), or an
    /// object it built itself — `new`, or a component it added (`AddComponent`, `Instantiate`, `CreateInstance`).
    /// </summary>
    private bool Owned(ExpressionSyntax expression)
    {
        var receiver = Receiver(expression);
        if (receiver is not null && Built(receiver)) return true;
        if (receiver is null) return false;
        switch (semantic.GetSymbolInfo(receiver).Symbol)
        {
            case ILocalSymbol local:
                if (local.Type.IsValueType && !local.IsRef) return true;
                return local.DeclaringSyntaxReferences.FirstOrDefault()?.GetSyntax() is VariableDeclaratorSyntax { Initializer.Value: var value } && Built(value);
            case IParameterSymbol parameter:
                return parameter.Type.IsValueType && parameter.RefKind == RefKind.None;
        }
        // `a.b.c = 1` where b is a struct held in a field of a value the function owns.
        return receiver is MemberAccessExpressionSyntax inner && (semantic.GetTypeInfo(inner).Type?.IsValueType ?? false) && Owned(inner);
    }

    private static bool Built(ExpressionSyntax value)
    {
        while (value is CastExpressionSyntax or ParenthesizedExpressionSyntax or BinaryExpressionSyntax { RawKind: (int)SyntaxKind.AsExpression })
            value = value switch
            {
                CastExpressionSyntax cast => cast.Expression,
                ParenthesizedExpressionSyntax parenthesized => parenthesized.Expression,
                _ => ((BinaryExpressionSyntax)value).Left,
            };
        return value switch
        {
            ObjectCreationExpressionSyntax or ImplicitObjectCreationExpressionSyntax => true,
            InvocationExpressionSyntax { Expression: var callee } => CalleeName(callee) is { } name && (Builders.Contains(name) || name is "Instantiate"),
            _ => false,
        };
    }

    private static string? CalleeName(ExpressionSyntax callee) => callee switch
    {
        MemberAccessExpressionSyntax access => access.Name.Identifier.ValueText,
        SimpleNameSyntax name => name.Identifier.ValueText,
        _ => null,
    };

    /// <summary>The access comes from a type that derives from the one declaring the member.</summary>
    private bool Subclass(ISymbol target)
    {
        if (target is INamedTypeSymbol || target.ContainingType is not { } declaring) return false;
        foreach (var type in types)
        {
            if (SymbolEqualityComparer.Default.Equals(type.OriginalDefinition, declaring)) return false;
            for (var @base = type.BaseType; @base is not null; @base = @base.BaseType)
                if (SymbolEqualityComparer.Default.Equals(@base.OriginalDefinition, declaring)) return true;
        }
        return false;
    }

    /// <summary>A constant is read by the compiler, never at run time.</summary>
    private static bool Constant(ISymbol target) => target is IFieldSymbol { IsConst: true };

    private void Emit(string key, SyntaxToken at, Access access, bool onLocal = false, bool owned = false, bool handedOver = false, bool subclass = false, bool constant = false)
    {
        var position = at.GetLocation().GetLineSpan().StartLinePosition;
        model.Add(new Reference(key, From, file, position.Line + 1, position.Character + 1, access)
        {
            InFunction = functionDepth > 0 || constant,
            InDecorator = decoratorDepth > 0,
            OnLocal = onLocal,
            Owned = owned,
            HandedOver = handedOver,
            Subclass = subclass,
        });
    }

    public override void VisitGlobalStatement(GlobalStatementSyntax node)
    {
        owners.Push(null);
        base.VisitGlobalStatement(node);
        owners.Pop();
    }

}
