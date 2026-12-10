import { defineRule, s } from "arclint";

interface ForbiddenTarget {
  package: string;
  owner?: string;
  names?: string[];
  except?: string[];
  reason: string;
}

export default defineRule({
  type: "calls/forbidden-targets",
  description: "report calls resolved to forbidden stdlib, builtin, or external targets, closing import-alias and dot-import loopholes",
  capability: "exact",
  params: s.object({
    forbid: s.array(s.object({
      package: s.string().describe("Resolved import path, or empty string for Go builtins."),
      owner: s.string().optional().describe("Owner type name; omit or empty for package-level functions/builtins, '*' for any owner."),
      names: s.array(s.string()).optional().describe("Forbidden target names; when omitted, every call in the package except `except` is forbidden."),
      except: s.array(s.string()).optional().describe("Allowed names when `names` is omitted."),
      reason: s.string().describe("Why this target is forbidden here."),
    })),
  }),
  check(ctx, params) {
    const rules = params.forbid as ForbiddenTarget[];
    for (const file of ctx.files("**/*.go")) {
      if (file.path.endsWith("_test.go")) continue;
      const facts = ctx.facts(file.path);
      if (!facts) continue;
      if (!facts.callsAvailable || !facts.resolvedCallsAvailable) {
        ctx.report({
          path: file.path,
          line: 1,
          message: `resolved calls of ${file.path} could not be read${facts.parseError ? `: ${facts.parseError}` : ""}`,
        });
        continue;
      }
      for (const call of facts.calls) {
        const target = call.target;
        if (!target || target.resolution !== "external") continue;
        const pkg = target.package ?? "";
        const owner = target.owner ?? "";
        const name = target.name ?? "";
        for (const rule of rules) {
          if (rule.package !== pkg) continue;
          const expectedOwner = rule.owner ?? "";
          if (expectedOwner !== "*" && expectedOwner !== owner) continue;
          if (rule.names && rule.names.length > 0) {
            if (!rule.names.includes(name)) continue;
          } else if (rule.except && rule.except.includes(name)) {
            continue;
          }
          const qualified = pkg ? (owner ? `${pkg}.${owner}.${name}` : `${pkg}.${name}`) : name;
          ctx.report({
            path: file.path,
            line: call.line,
            message: `forbidden call to ${qualified}: ${rule.reason}`,
          });
        }
      }
    }
  },
});
