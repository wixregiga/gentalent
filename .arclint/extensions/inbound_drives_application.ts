import { defineRule, s } from "arclint";

export default defineRule({
  type: "inbound/drives-the-application",
  description: "report an inbound adapter calling a driven port interface directly instead of going through an application use case",
  capability: "exact",
  params: s.object({
    inboundZones: s.array(s.string()).describe("Zones containing inbound/driving adapters."),
    portZones: s.array(s.string()).describe("Zones containing driven port interfaces."),
  }),
  check(ctx, params) {
    const inboundZones = params.inboundZones as string[];
    const portZones = params.portZones as string[];

    const portInterfaces = new Set<string>();
    for (const file of ctx.files("**/*.go")) {
      if (file.path.endsWith("_test.go")) continue;
      const facts = ctx.facts(file.path);
      if (!facts || !facts.zones.some(z => portZones.includes(z))) continue;
      if (!facts.declarationsAvailable) {
        ctx.report({
          path: file.path,
          line: 1,
          message: `declarations of ${file.path} could not be read${facts.parseError ? `: ${facts.parseError}` : ""}`,
        });
        continue;
      }
      for (const decl of facts.decls) {
        if (decl.kind === "interface") {
          portInterfaces.add(`${file.path}::${decl.name}`);
        }
      }
    }

    for (const file of ctx.files("**/*.go")) {
      if (file.path.endsWith("_test.go")) continue;
      const facts = ctx.facts(file.path);
      if (!facts || !facts.zones.some(z => inboundZones.includes(z))) continue;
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
        if (!target || target.resolution !== "declared" || !target.file || !target.owner) continue;
        if (!portInterfaces.has(`${target.file}::${target.owner}`)) continue;
        ctx.report({
          path: file.path,
          line: call.line,
          message: `inbound adapter calls driven port ${target.owner}.${target.name ?? call.callee} directly; route through an application command or query instead`,
        });
      }
    }
  },
});
