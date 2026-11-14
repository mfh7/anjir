"""Operation registry (foundation spec AD3/AD4): the one contract behind the CLI, hooks and HTTP.
Only public use cases from the spec's closed list are registered; internal helpers never are."""
API_VERSION = 1
READ, WRITE = "read", "write"
_OPS = {}


ANY, PAIRED = "any", "paired"  # allowed principals (spec AD3/AD8); FA adds the pairing that proves "paired"


class Operation:
    __slots__ = ("name", "kind", "fn", "input", "output", "doc", "principals")

    def __init__(self, name, kind, fn, input, output, doc, principals):
        self.name, self.kind, self.fn, self.input, self.output = name, kind, fn, input, output
        self.doc, self.principals = doc, principals


def operation(name, kind, input, output, principals=None):
    """Register fn(conn, identity, **args) -> dict under NAME. Default principals: reads ANY, writes PAIRED."""
    if kind not in (READ, WRITE):
        raise ValueError(f"operation {name}: kind must be read or write")
    if input.get("additionalProperties") is not False:
        raise ValueError(f"operation {name}: input schema must set additionalProperties: False "
                         f"(conn/identity can never arrive as args)")
    principals = tuple(principals or ((ANY,) if kind == READ else (PAIRED,)))

    def deco(fn):
        if name in _OPS:
            raise ValueError(f"operation {name} is registered twice")
        _OPS[name] = Operation(name, kind, fn, input, output, (fn.__doc__ or "").strip(), principals)
        return fn
    return deco


def get(name):
    return _OPS.get(name)


def call(name, conn, identity, args=None):
    """In-process call, the way the CLI and hooks use operations. Raises KeyError or ValueError (bad input)."""
    op = _OPS[name]
    args = {} if args is None else args
    errors = check(op.input, args)
    if errors:
        raise ValueError(f"{name}: " + "; ".join(errors))
    return op.fn(conn, identity, **args)


def schema():
    return {"$schema": "https://json-schema.org/draft/2020-12/schema", "title": "anjir API",
            "api_version": API_VERSION,
            "operations": {n: {"kind": o.kind, "doc": o.doc, "principals": list(o.principals),
                               "input": o.input, "output": o.output}
                           for n, o in sorted(_OPS.items())}}


_TYPES = {"object": dict, "array": list, "string": str, "integer": int, "number": (int, float),
          "boolean": bool, "null": type(None)}


def check(schema, value, path="$"):
    """A small JSON-schema subset (type, enum, required, properties, additionalProperties, items).
    ponytail: enough for our own schemas; switch to a full validator only if schemas outgrow this."""
    t = schema.get("type")
    if t:
        types = t if isinstance(t, list) else [t]
        if not any(isinstance(value, _TYPES[x]) and not (x in ("integer", "number") and isinstance(value, bool))
                   for x in types):
            return [f"{path}: expected {t}"]
    errs = []
    if "enum" in schema and value not in schema["enum"]:
        errs.append(f"{path}: not one of {schema['enum']}")
    if isinstance(value, dict):
        errs += [f"{path}.{k}: required" for k in schema.get("required", []) if k not in value]
        props = schema.get("properties", {})
        for k, v in value.items():
            if k in props:
                errs += check(props[k], v, f"{path}.{k}")
            elif schema.get("additionalProperties") is False:
                errs.append(f"{path}.{k}: not allowed")
    if isinstance(value, list) and "items" in schema:
        for i, v in enumerate(value):
            errs += check(schema["items"], v, f"{path}[{i}]")
    return errs
