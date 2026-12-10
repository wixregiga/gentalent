import { defineRule, s } from "arclint";

export default defineRule({
  type: "cqrs/one-use-case-per-file",
  description: "report command or query files that declare more than one exported use-case type, keeping each use case co-located in its own file",
  capability: "exact",
  params: s.object({
    zones: s.array(s.string()).describe("Command and query zones where each file declares at most one use case."),
  }),
  check(ctx, params) {
    const zones = params.zones as string[];
    for (const file of ctx.files("**/*.go")) {
      if (file.path.endsWith("_test.go")) continue;
      const facts = ctx.facts(file.path);
      if (!facts || !facts.zones.some(z => zones.includes(z))) continue;
      if (!facts.declarationsAvailable) {
        ctx.report({
          path: file.path,
          line: 1,
          message: `declarations of ${file.path} could not be read${facts.parseError ? `: ${facts.parseError}` : ""}`,
        });
        continue;
      }
      const ownersWithExportedMethod = new Set<string>();
      for (const decl of facts.decls) {
        if (decl.kind === "method" && decl.exported && decl.owner) {
          ownersWithExportedMethod.add(decl.owner);
        }
      }
      const useCases = facts.decls.filter(
        decl => decl.kind === "struct" && decl.exported && ownersWithExportedMethod.has(decl.name),
      );
      if (useCases.length <= 1) continue;
      const names = useCases.map(u => u.name).join(", ");
      for (const extra of useCases.slice(1)) {
        ctx.report({
          path: file.path,
          line: extra.startLine,
          message: `${file.path} declares multiple use cases (${names}); split each command or query into its own file`,
        });
      }
    }
  },
});
