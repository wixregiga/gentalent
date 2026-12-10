import { defineRule, s } from "arclint";

interface AllowedExternal {
  package: string;
  names?: string[];
}

export default defineRule({
  type: "application/holds-ports-and-values",
  description: "report any use-case struct field in application zones that holds something other than a port, a domain value, or an allowlisted value type",
  capability: "exact",
  params: s.object({
    holderZones: s.array(s.string()).describe("Zones whose struct fields are checked (e.g. command, query)."),
    portZones: s.array(s.string()).describe("Zones whose declared types are ports."),
    domainZones: s.array(s.string()).describe("Zones whose declared types are domain values."),
    allowExternal: s.array(s.object({
      package: s.string(),
      names: s.array(s.string()).optional(),
    })).optional().describe("Allowlisted stdlib/external value types."),
    allowFuncSignatures: s.array(s.string()).optional().describe("Allowlisted function-typed field signatures."),
  }),
  check(ctx, params) {
    const holderZones = params.holderZones as string[];
    const portZones = params.portZones as string[];
    const domainZones = params.domainZones as string[];
    const allowExternal = (params.allowExternal as AllowedExternal[] | undefined) ?? [];
    const allowFuncSignatures = (params.allowFuncSignatures as string[] | undefined) ?? [];

    const isAllowedExternal = (pkg: string, name: string): boolean => {
      if (pkg === "") return true;
      for (const entry of allowExternal) {
        if (entry.package !== pkg) continue;
        if (!entry.names || entry.names.length === 0 || entry.names.includes(name)) {
          return true;
        }
      }
      return false;
    };

    for (const file of ctx.files("**/*.go")) {
      if (file.path.endsWith("_test.go")) continue;
      const facts = ctx.facts(file.path);
      if (!facts) continue;
      if (!facts.zones.some(zone => holderZones.includes(zone))) continue;
      if (facts.zones.some(zone => portZones.includes(zone))) continue;
      if (!facts.declarationsAvailable || !facts.fieldTypesAvailable) {
        ctx.report({
          path: file.path,
          line: 1,
          message: `field types of ${file.path} could not be read${facts.parseError ? `: ${facts.parseError}` : ""}`,
        });
        continue;
      }
      for (const decl of facts.decls) {
        if (decl.kind !== "field") continue;
        const holds = decl.holds ?? [];
        if (holds.length === 0 && decl.type) {
          if (decl.type.resolution === "local" && decl.type.name?.startsWith("func(")) {
            if (!allowFuncSignatures.includes(decl.type.name)) {
              ctx.report({
                path: file.path,
                line: decl.startLine,
                message: `field ${decl.owner}.${decl.name} holds function type ${decl.type.name}; inject a port interface instead`,
              });
            }
          } else if (decl.type.resolution === "undetermined") {
            ctx.report({
              path: file.path,
              line: decl.startLine,
              message: `field ${decl.owner}.${decl.name} has an undetermined type${decl.type.reason ? ` (${decl.type.reason})` : ""}`,
            });
          }
          continue;
        }
        for (const held of holds) {
          if (held.resolution === "undetermined") {
            ctx.report({
              path: file.path,
              line: decl.startLine,
              message: `field ${decl.owner}.${decl.name} holds an undetermined type${held.reason ? ` (${held.reason})` : ""}`,
            });
            continue;
          }
          if (held.resolution === "local") {
            if (held.name?.startsWith("func(") && !allowFuncSignatures.includes(held.name)) {
              ctx.report({
                path: file.path,
                line: decl.startLine,
                message: `field ${decl.owner}.${decl.name} holds function type ${held.name}; inject a port interface instead`,
              });
            }
            continue;
          }
          if (held.resolution === "external") {
            const pkg = held.package ?? "";
            const name = held.name ?? "";
            if (!isAllowedExternal(pkg, name)) {
              ctx.report({
                path: file.path,
                line: decl.startLine,
                message: `field ${decl.owner}.${decl.name} holds ${pkg}.${name}; application use cases hold only ports and value types`,
              });
            }
            continue;
          }
          if (held.resolution === "declared" && held.file) {
            const targetZones = ctx.zoneOf(held.file);
            const sameDir = held.file.slice(0, held.file.lastIndexOf("/")) === file.dir;
            if (
              sameDir ||
              targetZones.some(z => portZones.includes(z) || domainZones.includes(z))
            ) {
              continue;
            }
            ctx.report({
              path: file.path,
              line: decl.startLine,
              message: `field ${decl.owner}.${decl.name} holds ${held.name ?? held.file} from outside port or domain zones`,
            });
          }
        }
      }
    }
  },
});
