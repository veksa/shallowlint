/**
 * The syntax layer: one pass of oxc over a file's text, producing its
 * {@link FileFacts}. It knows the shape of the code, not what names mean:
 * which identifiers may name an item, how each one is used (read, written,
 * mutated, called, named as a type), and which items the file declares.
 * The semantic layer later resolves the collected positions.
 */
import { parseSync, rawTransferSupported } from 'oxc-parser';

import type {
  AccessKind,
  FileFacts,
  ImportFact,
  ImportKind,
  ItemFact,
  ReferenceFact,
  Visibility,
} from './facts.js';

/** An oxc AST node, read loosely: the walker only needs `type`, the span and named children. */
interface Node {
  readonly type: string;
  readonly start: number;
  readonly end: number;
  readonly [key: string]: unknown;
}

const MUTATORS = new Set([
  'push',
  'pop',
  'shift',
  'unshift',
  'splice',
  'sort',
  'reverse',
  'fill',
  'copyWithin',
  'set',
  'add',
  'delete',
  'clear',
]);

/** Expression wrappers that do not change what is accessed. */
const TRANSPARENT = new Set([
  'TSNonNullExpression',
  'TSAsExpression',
  'TSSatisfiesExpression',
  'TSTypeAssertion',
  'ChainExpression',
  'ParenthesizedExpression',
]);

/** Children that hold types: everything under them is a type position. */
const TYPE_KEYS = new Set([
  'typeAnnotation',
  'returnType',
  'typeParameters',
  'typeArguments',
  'superTypeArguments',
  'implements',
]);

const GENERATED_HEADER = /@generated\b|do not edit|auto-?generated|\bcode generated\b/i;

function isNode(value: unknown): value is Node {
  return typeof value === 'object' && value !== null && typeof (value as { type?: unknown }).type === 'string';
}

function child(node: Node, key: string): Node | null {
  const value = node[key];
  return isNode(value) ? value : null;
}

function children(node: Node, key: string): Node[] {
  const value = node[key];
  return Array.isArray(value) ? value.filter(isNode) : [];
}

/** The name of a non-computed key (`items`, `#items`, `'items'`), or `null`. */
function keyName(node: Node): { name: string; position: number } | null {
  if (node['computed'] === true) return null;
  const key = child(node, 'key') ?? child(node, 'id');
  if (!key) return null;
  if (key.type === 'Identifier') return { name: String(key['name']), position: key.start };
  if (key.type === 'PrivateIdentifier') return { name: `#${String(key['name'])}`, position: key.start };
  if (key.type === 'Literal' && (typeof key['value'] === 'string' || typeof key['value'] === 'number')) {
    return { name: String(key['value']), position: key.start };
  }
  return null;
}

function decoratorNames(node: Node): string[] {
  return children(node, 'decorators').flatMap((decorator) => {
    let expression = child(decorator, 'expression');
    if (expression?.type === 'CallExpression') expression = child(expression, 'callee');
    while (expression?.type === 'MemberExpression') expression = child(expression, 'property');
    return expression?.type === 'Identifier' ? [String(expression['name'])] : [];
  });
}

function visibilityOf(node: Node, key: Node | null): Visibility {
  if (key?.type === 'PrivateIdentifier') return '#private';
  const accessibility = node['accessibility'];
  return accessibility === 'private' || accessibility === 'protected' ? accessibility : 'public';
}

function lineStartsOf(text: string): number[] {
  const starts = [0];
  for (let index = 0; index < text.length; index++) {
    if (text.charCodeAt(index) === 10) starts.push(index + 1);
  }
  return starts;
}

function stringValue(text: string, node: { start: number; end: number }): string | null {
  const raw = text.slice(node.start, node.end).trim();
  const quote = raw[0];
  if ((quote === "'" || quote === '"' || quote === '`') && raw.endsWith(quote) && raw.length >= 2) {
    const inner = raw.slice(1, -1);
    return quote === '`' && inner.includes('${') ? null : inner;
  }
  return null;
}

function unwrap(node: Node | null): Node | null {
  let current = node;
  while (current && (TRANSPARENT.has(current.type) || current.type === 'AwaitExpression')) {
    current = child(current, current.type === 'AwaitExpression' ? 'argument' : 'expression');
  }
  return current;
}

/** A plain receiver chain: `this`, `name`, `this.store.repository`. */
function isReceiver(node: Node | null): boolean {
  const current = unwrap(node);
  if (!current) return false;
  if (current.type === 'ThisExpression' || current.type === 'Identifier' || current.type === 'Super') return true;
  return current.type === 'MemberExpression' && current['computed'] !== true && isReceiver(child(current, 'object'));
}

/**
 * The position of the callee's name when `fn` only calls one function with its own parameters, else `null`.
 * `fn` is a function or arrow; an arrow held by a variable counts too.
 */
export function forwardOf(fn: Node | null): number | null {
  const node = unwrap(fn);
  if (!node || (node.type !== 'FunctionExpression' && node.type !== 'ArrowFunctionExpression' && node.type !== 'FunctionDeclaration')) {
    return null;
  }
  const parameters = new Set<string>();
  for (const parameter of children(node, 'params')) {
    const inner =
      parameter.type === 'RestElement' ? child(parameter, 'argument') : parameter.type === 'AssignmentPattern' ? child(parameter, 'left') : parameter;
    if (inner?.type !== 'Identifier') return null;
    parameters.add(String(inner['name']));
  }
  let body = child(node, 'body');
  if (body?.type === 'BlockStatement') {
    const statements = children(body, 'body');
    const [only] = statements;
    if (statements.length !== 1 || !only) return null;
    if (only.type === 'ReturnStatement') body = child(only, 'argument');
    else if (only.type === 'ExpressionStatement') body = child(only, 'expression');
    else return null;
  }
  const call = unwrap(body);
  if (call?.type !== 'CallExpression') return null;
  const used = new Set<string>();
  for (const argument of children(call, 'arguments')) {
    const value = argument.type === 'SpreadElement' ? child(argument, 'argument') : argument;
    if (value?.type !== 'Identifier') return null;
    const name = String(value['name']);
    if (!parameters.has(name) || used.has(name)) return null;
    used.add(name);
  }
  const callee = unwrap(child(call, 'callee'));
  if (callee?.type === 'Identifier') return callee.start;
  if (callee?.type === 'MemberExpression' && callee['computed'] !== true && isReceiver(child(callee, 'object'))) {
    const property = child(callee, 'property');
    return property?.type === 'Identifier' ? property.start : null;
  }
  return null;
}

const CONSTANT_LITERALS = new Set(['Literal', 'StringLiteral', 'NumericLiteral', 'BooleanLiteral', 'BigIntLiteral', 'RegExpLiteral']);
const CONSTANT_COLLECTIONS = new Set(['Set', 'Map']);

/**
 * A value fixed when written: literals; arithmetic over them and over other names (`spacing * 3`); arrays, objects,
 * sets and maps of them; a call that only scales constants (`length(720)`, `Platform.select({ ios: 1 })`).
 */
function isConstantValue(node: Node, depth = 0, operand = false): boolean {
  if (depth > 16) return false;
  const value = unwrap(node);
  if (!value) return false;
  const nested = (inner: Node | null, asOperand = false): boolean =>
    inner !== null && isConstantValue(inner, depth + 1, asOperand);
  switch (value.type) {
    case 'Identifier':
      return operand;
    case 'MemberExpression':
      // Inside a table an enum member — `[Kind.Header]` — is a fixed value; alone it is an alias.
      return (operand || depth > 0) && value['computed'] !== true && nested(child(value, 'object'), true);
    case 'CallExpression': {
      const args = children(value, 'arguments');
      const callee = unwrap(child(value, 'callee'));
      return (
        (callee?.type === 'Identifier' || callee?.type === 'MemberExpression') &&
        args.length > 0 &&
        args.every((argument) => nested(argument, true))
      );
    }
    case 'TemplateLiteral': {
      const expressions = children(value, 'expressions');
      return expressions.length === 0 || (operand && expressions.every((expression) => nested(expression, true)));
    }
    case 'ArrowFunctionExpression': {
      // A key or code builder — `(id) => \`code-${id}\`` — is a naming table with a slot, not behaviour.
      const body = unwrap(child(value, 'body'));
      return depth === 0 && value['expression'] === true && body?.type === 'TemplateLiteral' && nested(body, true);
    }
    case 'UnaryExpression':
      return nested(child(value, 'argument'), true);
    case 'BinaryExpression':
      return nested(child(value, 'left'), true) && nested(child(value, 'right'), true);
    case 'ArrayExpression':
      return children(value, 'elements').every((element) => nested(element));
    case 'ObjectExpression':
      return children(value, 'properties').every(
        // A computed key that is itself constant — `[Kind.Header]: …` — keeps a table a table.
        (property) =>
          property.type === 'Property' &&
          (property['computed'] !== true || nested(child(property, 'key'), true)) &&
          nested(child(property, 'value')),
      );
    case 'NewExpression': {
      const callee = unwrap(child(value, 'callee'));
      const args = children(value, 'arguments');
      return (
        callee?.type === 'Identifier' &&
        CONSTANT_COLLECTIONS.has(String(callee['name'])) &&
        args.length <= 1 &&
        args.every((argument) => nested(argument))
      );
    }
    default:
      return CONSTANT_LITERALS.has(value.type);
  }
}

/** The name a class extends: `Error` in `extends Error`, `HttpException` in `extends common.HttpException`. */
function superName(node: Node): string | null {
  const parent = unwrap(child(node, 'superClass'));
  if (parent?.type === 'Identifier') return String(parent['name']);
  const property = parent?.type === 'MemberExpression' ? child(parent, 'property') : null;
  return property?.type === 'Identifier' ? String(property['name']) : null;
}

/** The names a binding pattern declares: `a`, `{ b, c: d }`, `[e, ...f]`. */
/** Calls whose function argument is an immer recipe: its first parameter is a draft. */
const RECIPE_CALLS = new Set(['produce', 'createNextState', 'createReducer', 'case', 'addCase', 'addMatcher', 'addDefaultCase']);

/** The name a call calls: `produce` in `produce(…)`, `case` in `builder.case(…)`. */
function calleeName(call: Node): string | null {
  const callee = unwrap(child(call, 'callee'));
  if (callee?.type === 'Identifier') return String(callee['name']);
  const property = callee?.type === 'MemberExpression' ? unwrap(child(callee, 'property')) : null;
  return property?.type === 'Identifier' ? String(property['name']) : null;
}

function bindingNames(node: Node): string[] {
  switch (node.type) {
    case 'Identifier':
      return [String(node['name'])];
    case 'ObjectPattern':
      return children(node, 'properties').flatMap((property) => {
        const value = child(property, 'value') ?? child(property, 'argument');
        return value ? bindingNames(value) : [];
      });
    case 'ArrayPattern':
      return children(node, 'elements').flatMap(bindingNames);
    case 'AssignmentPattern': {
      const left = child(node, 'left');
      return left ? bindingNames(left) : [];
    }
    case 'RestElement': {
      const argument = child(node, 'argument');
      return argument ? bindingNames(argument) : [];
    }
    default:
      return [];
  }
}

/** `super(...)` or `this.x = value`: setting up fields, not logic of its own. */
function isInitialization(statement: Node): boolean {
  if (statement.type !== 'ExpressionStatement') return false;
  const expression = unwrap(child(statement, 'expression'));
  if (expression?.type === 'CallExpression') return unwrap(child(expression, 'callee'))?.type === 'Super';
  if (expression?.type !== 'AssignmentExpression') return false;
  const left = unwrap(child(expression, 'left'));
  return left?.type === 'MemberExpression' && unwrap(child(left, 'object'))?.type === 'ThisExpression';
}

function hasConstructorLogic(node: Node): boolean {
  const body = child(node, 'body');
  for (const member of body ? children(body, 'body') : []) {
    if (member.type !== 'MethodDefinition' || member['kind'] !== 'constructor') continue;
    const block = child(child(member, 'value') ?? member, 'body');
    return block ? children(block, 'body').some((statement) => !isInitialization(statement)) : false;
  }
  return false;
}

class Walker {
  readonly items: ItemFact[] = [];
  readonly references: ReferenceFact[] = [];
  readonly requires: ImportFact[] = [];

  private readonly ancestors: Node[] = [];
  private readonly itemStack: number[] = [];
  private functionDepth = 0;
  /** Names declared by `const`/`let`/`var` inside each enclosing function body; parameters are not among them. */
  private readonly locals: Set<string>[] = [];
  /** Per enclosing function: the names bound to an immer draft, everything under which is the recipe's own copy. */
  private readonly drafts: Set<string>[] = [];
  /**
   * Per enclosing function: the locals an object literal built, `const next = { ...prev, attributes: { ... } }`. A
   * write through named members of one builds the new value; through an index (`copy[id].field`) it reaches into an
   * object the literal only copied a reference to.
   */
  private readonly built: Set<string>[] = [];
  private decoratorDepth = 0;
  private typeDepth = 0;
  private readonly seenMembers = new Map<number | null, Set<string>>();

  constructor(
    private readonly text: string,
    private readonly exportedNames: ReadonlySet<string>,
  ) {}

  program(program: Node): void {
    for (const statement of children(program, 'body')) this.topLevel(statement);
  }

  // ── items ────────────────────────────────────────────────────────────────

  private addItem(
    item: Omit<ItemFact, 'parent' | 'visibility' | 'static' | 'readonly' | 'decorators' | 'forward' | 'constructorLogic' | 'constant' | 'extends'> &
      Partial<
        Pick<ItemFact, 'visibility' | 'static' | 'readonly' | 'decorators' | 'forward' | 'constructorLogic' | 'constant' | 'extends'>
      >,
    parent: number | null,
  ): boolean {
    // Overloads, accessor pairs and merged declarations: the first one stands for all.
    let names = this.seenMembers.get(parent);
    if (!names) this.seenMembers.set(parent, (names = new Set()));
    const key = `${item.name}\u0000${item.kind === 'type' || item.kind === 'interface' ? 'type' : 'value'}`;
    if (names.has(key)) return false;
    names.add(key);
    this.items.push({
      visibility: 'public',
      static: false,
      readonly: false,
      decorators: [],
      forward: null,
      constructorLogic: false,
      constant: false,
      extends: null,
      ...item,
      parent,
    });
    return true;
  }

  private topLevel(statement: Node): void {
    if (statement.type === 'ExportNamedDeclaration') {
      const declaration = child(statement, 'declaration');
      if (declaration) this.declaration(declaration, true, statement);
      return; // `export { a } from './a'` holds no references of its own.
    }
    if (statement.type === 'ExportDefaultDeclaration') {
      const declaration = child(statement, 'declaration');
      if (!declaration) return;
      const named = child(declaration, 'id');
      if (
        named &&
        (declaration.type === 'FunctionDeclaration' ||
          declaration.type === 'ClassDeclaration' ||
          declaration.type === 'TSInterfaceDeclaration')
      ) {
        this.declaration(declaration, true, statement);
        return;
      }
      if (
        declaration.type === 'FunctionDeclaration' ||
        declaration.type === 'ClassDeclaration' ||
        declaration.type === 'FunctionExpression' ||
        declaration.type === 'ArrowFunctionExpression' ||
        declaration.type === 'ClassExpression'
      ) {
        this.addItem({ position: statement.start, name: 'default', kind: 'default', exported: true }, null);
        if (declaration.type === 'ClassDeclaration' || declaration.type === 'ClassExpression') {
          this.classBody(declaration, statement.start, true);
        } else {
          this.within(statement.start, () => this.visit(declaration, statement, 'declaration'));
        }
        return;
      }
      if (declaration.type === 'Identifier') {
        this.visit(declaration, statement, 'declaration');
        return;
      }
      this.addItem({ position: statement.start, name: 'default', kind: 'default', exported: true }, null);
      this.within(statement.start, () => {
        this.objectMembers(declaration, statement.start, true);
        this.visit(declaration, statement, 'declaration');
      });
      return;
    }
    if (
      statement.type === 'ImportDeclaration' ||
      statement.type === 'ExportAllDeclaration' ||
      statement.type === 'TSImportEqualsDeclaration' ||
      statement.type === 'TSExportAssignment' ||
      statement.type === 'TSNamespaceExportDeclaration'
    ) {
      if (statement.type === 'TSExportAssignment') this.visit(statement, null, 'body');
      return;
    }
    this.declaration(statement, false, null);
  }

  private exportedName(name: string, exported: boolean): boolean {
    return exported || this.exportedNames.has(name);
  }

  private declaration(node: Node, exported: boolean, parent: Node | null): void {
    const id = child(node, 'id');
    const name = id?.type === 'Identifier' ? String(id['name']) : null;
    switch (node.type) {
      case 'FunctionDeclaration':
      case 'TSDeclareFunction': {
        if (name && id) {
          this.addItem(
            { position: id.start, name, kind: 'function', exported: this.exportedName(name, exported), forward: forwardOf(node) },
            null,
          );
          this.within(id.start, () => this.visit(node, parent, 'declaration'));
        } else {
          this.visit(node, parent, 'declaration');
        }
        return;
      }
      case 'ClassDeclaration': {
        if (name && id) {
          const isExported = this.exportedName(name, exported);
          this.addItem(
            {
              position: id.start,
              name,
              kind: 'class',
              exported: isExported,
              decorators: decoratorNames(node),
              constructorLogic: hasConstructorLogic(node),
              extends: superName(node),
            },
            null,
          );
          this.classBody(node, id.start, isExported);
        } else {
          this.visit(node, parent, 'declaration');
        }
        return;
      }
      case 'TSInterfaceDeclaration': {
        if (!name || !id) return;
        const isExported = this.exportedName(name, exported);
        this.addItem({ position: id.start, name, kind: 'interface', exported: isExported }, null);
        this.typeMembers(child(node, 'body'), 'body', id.start, isExported);
        this.within(id.start, () => this.inType(() => this.visitChildren(node, ['id', 'body'])));
        return;
      }
      case 'TSTypeAliasDeclaration': {
        if (!name || !id) return;
        const isExported = this.exportedName(name, exported);
        this.addItem({ position: id.start, name, kind: 'type', exported: isExported }, null);
        const annotation = child(node, 'typeAnnotation');
        if (annotation?.type === 'TSTypeLiteral') this.typeMembers(annotation, 'members', id.start, isExported);
        this.within(id.start, () => this.inType(() => this.visitChildren(node, ['id'])));
        return;
      }
      case 'TSEnumDeclaration': {
        if (!name || !id) return;
        const isExported = this.exportedName(name, exported);
        this.addItem({ position: id.start, name, kind: 'enum', exported: isExported }, null);
        const body = child(node, 'body');
        for (const member of body ? children(body, 'members') : []) {
          const key = keyName(member);
          if (key) {
            this.addItem({ position: key.position, name: key.name, kind: 'enum-member', exported: isExported }, id.start);
          }
          const initializer = child(member, 'initializer');
          if (initializer) this.within(id.start, () => this.visit(initializer, member, 'initializer'));
        }
        return;
      }
      case 'VariableDeclaration': {
        for (const declarator of children(node, 'declarations')) {
          const target = child(declarator, 'id');
          const init = child(declarator, 'init');
          if (target?.type === 'Identifier') {
            const variable = String(target['name']);
            const isExported = this.exportedName(variable, exported);
            this.addItem(
              {
                position: target.start,
                name: variable,
                kind: 'variable',
                exported: isExported,
                forward: init ? forwardOf(init) : null,
                constant: node['kind'] === 'const' && init !== null && isConstantValue(init),
              },
              null,
            );
            this.within(target.start, () => {
              const annotation = child(target, 'typeAnnotation');
              if (annotation) this.inType(() => this.visit(annotation, target, 'typeAnnotation'));
              if (init) {
                this.objectMembers(init, target.start, isExported);
                this.visit(init, declarator, 'init');
              }
            });
          } else {
            if (target) this.pattern(target, declarator);
            if (init) this.visit(init, declarator, 'init');
          }
        }
        return;
      }
      case 'TSModuleDeclaration':
      case 'TSGlobalDeclaration':
        return; // Namespaces and `declare global` are left to the checker's own model.
      default:
        this.visit(node, parent, 'body');
    }
  }

  private classBody(node: Node, classPosition: number, exported: boolean): void {
    const outside = ['id', 'body', 'decorators'];
    this.decorators(node);
    this.within(classPosition, () => this.visitChildren(node, outside));
    const body = child(node, 'body');
    for (const member of body ? children(body, 'body') : []) {
      this.decorators(member);
      const key = child(member, 'key');
      const named = keyName(member);
      const common = {
        exported,
        visibility: visibilityOf(member, key),
        static: member['static'] === true,
        readonly: member['readonly'] === true,
        decorators: decoratorNames(member),
      };
      switch (member.type) {
        case 'PropertyDefinition':
        case 'TSAbstractPropertyDefinition':
        case 'AccessorProperty':
        case 'TSAbstractAccessorProperty': {
          if (named) this.addItem({ ...common, position: named.position, name: named.name, kind: 'field' }, classPosition);
          const at = named?.position ?? classPosition;
          this.within(at, () => this.visitChildren(member, ['key', 'decorators'], member['computed'] === true));
          break;
        }
        case 'MethodDefinition':
        case 'TSAbstractMethodDefinition': {
          const kind = member['kind'];
          if (kind === 'constructor') {
            const value = child(member, 'value');
            for (const parameter of value ? children(value, 'params') : []) {
              if (parameter.type !== 'TSParameterProperty') continue;
              const inner = child(parameter, 'parameter');
              const target = inner?.type === 'AssignmentPattern' ? child(inner, 'left') : inner;
              if (target?.type === 'Identifier') {
                this.addItem(
                  {
                    position: target.start,
                    name: String(target['name']),
                    kind: 'field',
                    exported,
                    visibility: visibilityOf(parameter, null),
                    static: false,
                    readonly: parameter['readonly'] === true,
                    decorators: decoratorNames(parameter),
                  },
                  classPosition,
                );
              }
            }
            this.within(classPosition, () => this.visitChildren(member, ['key', 'decorators']));
            break;
          }
          if (named) {
            this.addItem(
              {
                ...common,
                position: named.position,
                name: named.name,
                kind: kind === 'method' ? 'method' : 'accessor',
                forward: kind === 'method' ? forwardOf(child(member, 'value')) : null,
              },
              classPosition,
            );
          }
          const at = named?.position ?? classPosition;
          this.within(at, () => this.visitChildren(member, ['key', 'decorators'], member['computed'] === true));
          break;
        }
        default:
          this.within(classPosition, () => this.visit(member, body, 'body'));
      }
    }
  }

  private typeMembers(container: Node | null, key: string, parent: number, exported: boolean): void {
    if (!container) return;
    for (const member of children(container, key)) {
      if (member.type !== 'TSPropertySignature' && member.type !== 'TSMethodSignature') continue;
      const named = keyName(member);
      if (!named) continue;
      this.addItem(
        {
          position: named.position,
          name: named.name,
          kind: member.type === 'TSMethodSignature' ? 'method' : 'field',
          exported,
          readonly: member['readonly'] === true,
        },
        parent,
      );
    }
  }

  /** Members of an object literal that a top-level const or default export holds: `export const api = { get() {} }`. */
  private objectMembers(init: Node, parent: number, exported: boolean): void {
    let object: Node | null = init;
    while (object && TRANSPARENT.has(object.type)) object = child(object, 'expression');
    if (object?.type !== 'ObjectExpression') return;
    for (const property of children(object, 'properties')) {
      if (property.type !== 'Property') continue;
      const named = keyName(property);
      if (!named) continue;
      const value = child(property, 'value');
      const isFunction =
        property['method'] === true ||
        value?.type === 'FunctionExpression' ||
        value?.type === 'ArrowFunctionExpression';
      this.addItem(
        {
          position: named.position,
          name: named.name,
          kind: isFunction ? 'method' : 'property',
          exported,
          forward: isFunction ? forwardOf(value) : null,
        },
        parent,
      );
    }
  }

  // ── references ───────────────────────────────────────────────────────────

  private within(item: number, run: () => void): void {
    this.itemStack.push(item);
    try {
      run();
    } finally {
      this.itemStack.pop();
    }
  }

  private inType(run: () => void): void {
    this.typeDepth++;
    try {
      run();
    } finally {
      this.typeDepth--;
    }
  }

  private decorators(node: Node): void {
    const list = children(node, 'decorators');
    if (list.length === 0) return;
    this.decoratorDepth++;
    try {
      for (const decorator of list) this.visit(decorator, node, 'decorators');
    } finally {
      this.decoratorDepth--;
    }
  }

  private visitChildren(node: Node, skip: readonly string[], computedKey = false): void {
    for (const key of Object.keys(node)) {
      if (key === 'type' || key === 'start' || key === 'end') continue;
      if (skip.includes(key) && !(computedKey && key === 'key')) continue;
      const value = node[key];
      if (Array.isArray(value)) {
        for (const element of value) if (isNode(element)) this.visit(element, node, key);
      } else if (isNode(value)) {
        this.visit(value, node, key);
      }
    }
  }

  private reference(
    node: Node,
    name: string,
    access: AccessKind,
    {
      via = null,
      local = false,
      jsx = false,
      handedOver = false,
    }: { via?: number | null; local?: boolean; jsx?: boolean; handedOver?: boolean } = {},
  ): void {
    const kind = this.typeDepth > 0 ? 'type' : access;
    this.references.push({
      position: node.start,
      name,
      access: kind,
      via: access === 'mutate' ? via : null,
      onLocal: local && (kind === 'write' || kind === 'mutate'),
      jsx,
      handedOver: handedOver && kind === 'read',
      from: this.itemStack.at(-1) ?? null,
      inFunction: this.functionDepth > 0,
      inDecorator: this.decoratorDepth > 0,
    });
  }

  /** The node `node` stands in for once wrappers like `x!` and `x as T` are peeled off, and that node's parent. */
  private effective(node: Node, depth: number): { node: Node; parent: Node | undefined } {
    let current = node;
    let index = depth;
    while (index > 0) {
      const parent = this.ancestors[index - 1];
      if (!parent || !TRANSPARENT.has(parent.type)) break;
      current = parent;
      index--;
    }
    return { node: current, parent: this.ancestors[index - 1] };
  }

  /** How the expression at the top of the ancestor stack is used. */
  private accessOf(expression: Node): AccessKind {
    const depth = this.ancestors.length;
    const { node, parent } = this.effective(expression, depth);
    if (!parent) return 'read';
    if (parent.type === 'AssignmentExpression' && parent['left'] === node) return 'write';
    if (parent.type === 'UpdateExpression') return 'write';
    if (parent.type === 'UnaryExpression' && parent['operator'] === 'delete') return 'write';
    if ((parent.type === 'CallExpression' || parent.type === 'NewExpression') && parent['callee'] === node) return 'call';
    if (parent.type === 'TaggedTemplateExpression' && parent['tag'] === node) return 'call';
    if (parent.type === 'MemberExpression' && parent['object'] === node) {
      const outer = this.ancestors.indexOf(parent);
      const { node: member, parent: user } = this.effective(parent, outer);
      if (!user) return 'read';
      if (user.type === 'AssignmentExpression' && user['left'] === member) return 'mutate';
      if (user.type === 'UpdateExpression') return 'mutate';
      if (user.type === 'UnaryExpression' && user['operator'] === 'delete') return 'mutate';
      const property = child(parent, 'property');
      if (
        user.type === 'CallExpression' &&
        user['callee'] === member &&
        parent['computed'] !== true &&
        property?.type === 'Identifier' &&
        MUTATORS.has(String(property['name']))
      ) {
        return 'mutate';
      }
    }
    return 'read';
  }

  /** The name is only passed on: a call argument, an array element, an object value or a spread. */
  private isHandedOver(name: Node): boolean {
    const { node, parent } = this.effective(name, this.ancestors.length);
    if (!parent) return false;
    switch (parent.type) {
      case 'CallExpression':
      case 'NewExpression':
        return parent['callee'] !== node;
      case 'ArrayExpression':
      case 'SpreadElement':
        return true;
      case 'Property':
        return parent['value'] === node;
      default:
        return false;
    }
  }

  /**
   * The names the first parameter of an immer recipe binds: a function passed to `produce`, `createReducer` or a
   * reducer builder's `case`/`addCase`, or a method under `reducers` in `createSlice({ reducers: { … } })`.
   */
  private draftOf(fn: Node): string[] {
    const first = children(fn, 'params')[0];
    if (!first) return [];
    const { node, parent } = this.effective(fn, this.ancestors.length);
    if (parent?.type === 'CallExpression' && parent['callee'] !== node && RECIPE_CALLS.has(calleeName(parent) ?? '')) {
      return bindingNames(first);
    }
    const index = this.ancestors.lastIndexOf(parent as Node);
    const object = index > 0 ? this.ancestors[index - 1] : undefined;
    const holder = index > 1 ? this.ancestors[index - 2] : undefined;
    const key = holder?.type === 'Property' ? unwrap(child(holder, 'key')) : null;
    const inReducers =
      parent?.type === 'Property' &&
      parent['value'] === node &&
      object?.type === 'ObjectExpression' &&
      key?.type === 'Identifier' &&
      String(key['name']) === 'reducers';
    return inReducers ? bindingNames(first) : [];
  }

  /** `object` is a variable declared inside one of the enclosing function bodies, or lies under an immer draft. */
  private isLocal(object: Node | null): boolean {
    let receiver = unwrap(object);
    if (receiver?.type === 'Identifier' && this.locals.some((scope) => scope.has(String(receiver?.['name'])))) return true;
    let computed = false;
    for (let guard = 0; receiver?.type === 'MemberExpression' && guard < 64; guard++) {
      if (receiver['computed']) computed = true;
      receiver = unwrap(child(receiver, 'object'));
    }
    if (receiver?.type !== 'Identifier') return false;
    const root = String(receiver['name']);
    if (this.drafts.some((scope) => scope.has(root))) return true;
    return !computed && (this.built.at(-1)?.has(root) ?? false);
  }

  /** The method name of a mutating call on the expression — `set` in `x.store.set(k, v)` — or `null`. */
  private mutatorOf(expression: Node): number | null {
    const depth = this.ancestors.length;
    const { node, parent } = this.effective(expression, depth);
    if (parent?.type !== 'MemberExpression' || parent['object'] !== node) return null;
    const property = child(parent, 'property');
    return property?.type === 'Identifier' && MUTATORS.has(String(property['name'])) ? property.start : null;
  }

  /** Binding patterns: their names declare, their keys read properties of the destructured value. */
  private pattern(node: Node, parent: Node): void {
    this.ancestors.push(parent);
    try {
      switch (node.type) {
        case 'Identifier': {
          const annotation = child(node, 'typeAnnotation');
          if (annotation) this.inType(() => this.visit(annotation, node, 'typeAnnotation'));
          return;
        }
        case 'ObjectPattern':
          for (const property of children(node, 'properties')) {
            if (property.type === 'RestElement') {
              const argument = child(property, 'argument');
              if (argument) this.pattern(argument, property);
              continue;
            }
            const key = child(property, 'key');
            if (key && property['computed'] === true) this.visit(key, property, 'key');
            else if (key?.type === 'Identifier') this.reference(key, String(key['name']), 'read');
            const value = child(property, 'value');
            if (value) this.pattern(value, property);
          }
          this.typeOf(node);
          return;
        case 'ArrayPattern':
          for (const element of children(node, 'elements')) this.pattern(element, node);
          this.typeOf(node);
          return;
        case 'AssignmentPattern': {
          const left = child(node, 'left');
          const right = child(node, 'right');
          if (left) this.pattern(left, node);
          if (right) this.visit(right, node, 'right');
          return;
        }
        case 'RestElement': {
          const argument = child(node, 'argument');
          if (argument) this.pattern(argument, node);
          this.typeOf(node);
          return;
        }
        case 'TSParameterProperty': {
          const inner = child(node, 'parameter');
          this.decorators(node);
          if (inner) this.pattern(inner, node);
          return;
        }
        default:
          // A member expression or other target in a destructuring assignment.
          this.ancestors.pop();
          this.visit(node, parent, 'left');
          this.ancestors.push(parent);
      }
    } finally {
      this.ancestors.pop();
    }
  }

  private typeOf(node: Node): void {
    const annotation = child(node, 'typeAnnotation');
    if (annotation) this.inType(() => this.visit(annotation, node, 'typeAnnotation'));
  }

  private visit(node: Node, parent: Node | null, key: string): void {
    switch (node.type) {
      case 'Identifier': {
        if (this.isBinding(parent, key)) return;
        this.reference(node, String(node['name']), this.accessOf(node), {
          via: this.mutatorOf(node),
          handedOver: this.isHandedOver(node),
        });
        this.visitTypeAnnotation(node);
        return;
      }
      case 'JSXIdentifier': {
        if (parent?.type === 'JSXClosingElement' || parent?.type === 'JSXAttribute') return;
        const name = String(node['name']);
        const isComponent = parent?.type === 'JSXMemberExpression' || /^[A-Z_$]/.test(name);
        if (isComponent) {
          this.reference(node, name, parent?.type === 'JSXMemberExpression' && key === 'property' ? 'read' : 'call', {
            jsx: true,
          });
        }
        return;
      }
      case 'JSXClosingElement':
        return;
      case 'MemberExpression': {
        this.ancestors.push(node);
        try {
          const object = child(node, 'object');
          if (object) this.visit(object, node, 'object');
          const property = child(node, 'property');
          if (!property) return;
          if (node['computed'] === true) {
            this.visit(property, node, 'property');
          } else if (property.type === 'Identifier' || property.type === 'PrivateIdentifier') {
            this.ancestors.pop();
            const name = property.type === 'PrivateIdentifier' ? `#${String(property['name'])}` : String(property['name']);
            this.reference(property, name, this.accessOf(node), { via: this.mutatorOf(node), local: this.isLocal(object) });
            this.ancestors.push(node);
          }
        } finally {
          this.ancestors.pop();
        }
        return;
      }
      case 'Property': {
        if (parent?.type === 'ObjectPattern') {
          this.pattern(parent, this.ancestors.at(-1) ?? parent);
          return;
        }
        this.ancestors.push(node);
        try {
          const value = child(node, 'value');
          if (node['computed'] === true) {
            const propertyKey = child(node, 'key');
            if (propertyKey) this.visit(propertyKey, node, 'key');
          }
          if (value) this.visit(value, node, 'value');
        } finally {
          this.ancestors.pop();
        }
        return;
      }
      case 'FunctionDeclaration':
      case 'FunctionExpression':
      case 'ArrowFunctionExpression':
      case 'TSDeclareFunction':
      case 'TSEmptyBodyFunctionExpression': {
        // An immer recipe's draft is the function's own copy to fill in, like a local.
        const draft = this.draftOf(node);
        this.ancestors.push(node);
        try {
          this.typeOf(node);
          const returnType = child(node, 'returnType');
          if (returnType) this.inType(() => this.visit(returnType, node, 'returnType'));
          const typeParameters = child(node, 'typeParameters');
          if (typeParameters) this.inType(() => this.visit(typeParameters, node, 'typeParameters'));
          for (const parameter of children(node, 'params')) this.pattern(parameter, node);
          const body = child(node, 'body');
          if (body) {
            this.functionDepth++;
            this.locals.push(new Set());
            this.drafts.push(new Set(draft));
            this.built.push(new Set());
            try {
              this.visit(body, node, 'body');
            } finally {
              this.locals.pop();
              this.drafts.pop();
              this.built.pop();
              this.functionDepth--;
            }
          }
        } finally {
          this.ancestors.pop();
        }
        return;
      }
      case 'VariableDeclarator': {
        this.ancestors.push(node);
        try {
          const target = child(node, 'id');
          if (target) {
            const scope = this.locals.at(-1);
            if (scope) for (const name of bindingNames(target)) scope.add(name);
            if (target.type === 'Identifier' && unwrap(child(node, 'init'))?.type === 'ObjectExpression') {
              this.built.at(-1)?.add(String(target['name']));
            }
            this.pattern(target, node);
          }
          const init = child(node, 'init');
          if (init) this.visit(init, node, 'init');
        } finally {
          this.ancestors.pop();
        }
        return;
      }
      case 'CatchClause': {
        this.ancestors.push(node);
        try {
          const param = child(node, 'param');
          if (param) this.pattern(param, node);
          const body = child(node, 'body');
          if (body) this.visit(body, node, 'body');
        } finally {
          this.ancestors.pop();
        }
        return;
      }
      case 'ClassDeclaration':
      case 'ClassExpression': {
        this.decorators(node);
        this.ancestors.push(node);
        try {
          this.visitChildren(node, ['id', 'decorators']);
        } finally {
          this.ancestors.pop();
        }
        return;
      }
      case 'MethodDefinition':
      case 'PropertyDefinition':
      case 'AccessorProperty':
      case 'TSAbstractMethodDefinition':
      case 'TSAbstractPropertyDefinition': {
        this.decorators(node);
        this.ancestors.push(node);
        try {
          this.visitChildren(node, ['key', 'decorators'], node['computed'] === true);
        } finally {
          this.ancestors.pop();
        }
        return;
      }
      case 'LabeledStatement':
      case 'BreakStatement':
      case 'ContinueStatement': {
        const body = child(node, 'body');
        if (body) this.visit(body, node, 'body');
        return;
      }
      case 'MetaProperty':
      case 'ImportDeclaration':
      case 'ExportAllDeclaration':
      case 'TSImportType':
      case 'TSPropertySignature':
      case 'TSMethodSignature':
      case 'TSIndexSignature':
        if (node.type === 'TSPropertySignature' || node.type === 'TSMethodSignature' || node.type === 'TSIndexSignature') {
          this.ancestors.push(node);
          try {
            this.visitChildren(node, ['key'], node['computed'] === true);
          } finally {
            this.ancestors.pop();
          }
        }
        return;
      case 'TSTypeParameter': {
        this.ancestors.push(node);
        try {
          this.inType(() => this.visitChildren(node, ['name']));
        } finally {
          this.ancestors.pop();
        }
        return;
      }
      case 'TSQualifiedName': {
        const left = child(node, 'left');
        if (left) this.visit(left, node, 'left');
        const right = child(node, 'right');
        if (right?.type === 'Identifier') this.reference(right, String(right['name']), 'type');
        return;
      }
      case 'TSEnumMember': {
        const initializer = child(node, 'initializer');
        if (initializer) this.visit(initializer, node, 'initializer');
        return;
      }
      case 'TSModuleDeclaration':
        return;
      case 'CallExpression': {
        this.requireCall(node);
        break;
      }
      default:
        break;
    }
    this.ancestors.push(node);
    try {
      for (const childKey of Object.keys(node)) {
        if (childKey === 'type' || childKey === 'start' || childKey === 'end') continue;
        const value = node[childKey];
        const asType = TYPE_KEYS.has(childKey) || (node.type === 'TSInterfaceDeclaration' && childKey === 'extends');
        const run = (element: Node): void => {
          if (asType) this.inType(() => this.visit(element, node, childKey));
          else this.visit(element, node, childKey);
        };
        if (Array.isArray(value)) {
          for (const element of value) if (isNode(element)) run(element);
        } else if (isNode(value)) {
          run(value);
        }
      }
    } finally {
      this.ancestors.pop();
    }
  }

  private visitTypeAnnotation(node: Node): void {
    const annotation = child(node, 'typeAnnotation');
    if (annotation) this.inType(() => this.visit(annotation, node, 'typeAnnotation'));
  }

  /** Whether an identifier in `parent[key]` declares or labels rather than refers. */
  private isBinding(parent: Node | null, key: string): boolean {
    if (!parent) return false;
    switch (parent.type) {
      case 'FunctionDeclaration':
      case 'FunctionExpression':
      case 'ClassDeclaration':
      case 'ClassExpression':
      case 'TSInterfaceDeclaration':
      case 'TSTypeAliasDeclaration':
      case 'TSEnumDeclaration':
      case 'TSModuleDeclaration':
        return key === 'id';
      case 'TSEnumMember':
        return key === 'id';
      case 'JSXAttribute':
        return key === 'name';
      case 'TSTypeParameter':
        return key === 'name';
      case 'TSTypePredicate':
        return key === 'parameterName';
      case 'ExportSpecifier':
      case 'ImportSpecifier':
      case 'ImportDefaultSpecifier':
      case 'ImportNamespaceSpecifier':
        return true;
      case 'TSMappedType':
        return key === 'key';
      default:
        return false;
    }
  }

  private requireCall(node: Node): void {
    const callee = child(node, 'callee');
    const [argument] = children(node, 'arguments');
    if (callee?.type !== 'Identifier' || callee['name'] !== 'require' || !argument) return;
    const specifier = stringValue(this.text, argument);
    if (specifier === null) return;
    this.requires.push({ specifier, kind: 'require', reexport: false, names: [], bindings: [], position: argument.start });
  }
}

interface EsmEntry {
  readonly isType: boolean;
  readonly localName?: { readonly value?: string | null; readonly name?: string | null };
  readonly exportName?: { readonly kind: string; readonly name: string | null };
  readonly importName?: { readonly kind: string };
  readonly moduleRequest?: { readonly value: string; readonly start: number } | null;
}

interface EsmImport {
  readonly moduleRequest: { readonly value: string; readonly start: number };
  readonly entries: readonly EsmEntry[];
}

interface EsmExport {
  readonly entries: readonly EsmEntry[];
}

function imports(
  module: {
    staticImports: readonly EsmImport[];
    staticExports: readonly EsmExport[];
    dynamicImports: readonly { moduleRequest: { start: number; end: number } }[];
  },
  text: string,
): ImportFact[] {
  const facts: ImportFact[] = [];
  for (const statement of module.staticImports) {
    const { entries } = statement;
    const kind: ImportKind =
      entries.length === 0 ? 'side-effect' : entries.every((entry) => entry.isType) ? 'type' : 'value';
    facts.push({
      specifier: statement.moduleRequest.value,
      kind,
      reexport: false,
      names: entries.filter((entry) => !entry.isType).map((entry) => entry.localName?.value ?? '').filter(Boolean),
      bindings: entries.map((entry) => entry.localName?.value ?? '').filter(Boolean),
      position: statement.moduleRequest.start,
    });
  }
  const reexports = new Map<string, { position: number; types: boolean[] }>();
  for (const statement of module.staticExports) {
    for (const entry of statement.entries) {
      if (!entry.moduleRequest) continue;
      const existing = reexports.get(`${entry.moduleRequest.start}`);
      if (existing) existing.types.push(entry.isType);
      else reexports.set(`${entry.moduleRequest.start}`, { position: entry.moduleRequest.start, types: [entry.isType] });
      if (!existing) {
        facts.push({ specifier: entry.moduleRequest.value, kind: 'value', reexport: true, names: [], bindings: [], position: entry.moduleRequest.start });
      }
    }
  }
  for (let index = 0; index < facts.length; index++) {
    const fact = facts[index];
    if (!fact?.reexport) continue;
    const types = reexports.get(`${fact.position}`)?.types ?? [];
    if (types.length > 0 && types.every(Boolean)) facts[index] = { ...fact, kind: 'type' };
  }
  for (const dynamic of module.dynamicImports) {
    const specifier = stringValue(text, dynamic.moduleRequest);
    if (specifier !== null) {
      facts.push({ specifier, kind: 'dynamic', reexport: false, names: [], bindings: [], position: dynamic.moduleRequest.start });
    }
  }
  return facts;
}

/** Local names exported by `export { a, b as c }` without a source. */
function locallyExported(module: { staticExports: readonly EsmExport[] }): Set<string> {
  const names = new Set<string>();
  for (const statement of module.staticExports) {
    for (const entry of statement.entries) {
      if (entry.moduleRequest) continue;
      const local = entry.localName?.name;
      if (local) names.add(local);
    }
  }
  return names;
}

function hasGeneratedHeader(comments: readonly { value: string; start: number }[], firstStatement: number): boolean {
  return comments.some((comment) => comment.start < Math.min(firstStatement, 4096) && GENERATED_HEADER.test(comment.value));
}

/**
 * The tree comes over as raw memory, not as JSON: five times faster, the same tree. Platforms without it (32-bit,
 * WebAssembly) take JSON.
 */
const RAW_TRANSFER = rawTransferSupported();
/** The option is in the parser's code, not yet in its types. */
const PARSE_OPTIONS = { astType: 'ts', preserveParens: false, experimentalRawTransfer: RAW_TRANSFER } as Parameters<typeof parseSync>[2];

/** Facts of one file. `fileName` picks the language by its extension. */
export function readFacts(fileName: string, text: string): FileFacts {
  const result = parseSync(fileName, text, PARSE_OPTIONS);
  const program = result.program as unknown as Node;
  const module = result.module as unknown as Parameters<typeof imports>[0];
  const localExports = locallyExported(module);
  const walker = new Walker(text, localExports);
  walker.program(program);
  const body = children(program, 'body');
  const firstStatement = body[0]?.start ?? text.length;
  return {
    imports: [...imports(module, text), ...walker.requires],
    items: walker.items,
    references: walker.references,
    lineStarts: lineStartsOf(text),
    localExports: [...localExports],
    generatedHeader: hasGeneratedHeader(result.comments, firstStatement),
    parseErrors: result.errors.map((error) => error.message),
  };
}
