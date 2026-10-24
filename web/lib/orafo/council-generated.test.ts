import { readFileSync } from 'node:fs';
import ts from 'typescript';
import { describe, expect, it } from 'vitest';

// The pre-existing generated file trails other API modules. Verify the exact
// Council-only generator projection without accepting unrelated type drift.
const api = JSON.parse(readFileSync(new URL('../../../backend/openapi.json', import.meta.url), 'utf8'));
const declaration = ts.createSourceFile('api.d.ts', readFileSync(new URL('../../../backend/generated/api.d.ts', import.meta.url), 'utf8'), ts.ScriptTarget.Latest, true, ts.ScriptKind.TS);
const components = declaration.statements.find((node): node is ts.InterfaceDeclaration => ts.isInterfaceDeclaration(node) && node.name.text === 'components')!;
const schemas = (components.members.find(node => node.name?.getText(declaration) === 'schemas') as ts.PropertySignature).type as ts.TypeLiteralNode;

function propertiesOf(type: ts.TypeNode): ts.PropertySignature[] {
  if (ts.isTypeLiteralNode(type)) return type.members.filter(ts.isPropertySignature);
  if (ts.isIntersectionTypeNode(type)) return type.types.flatMap(propertiesOf);
  if (ts.isParenthesizedTypeNode(type)) return propertiesOf(type.type);
  return [];
}

describe('Council public generated API projection', () => {
  it('matches every changed public Council property and its optionality to OpenAPI', () => {
    for (const name of ['CouncilAction', 'CouncilActionExecution', 'CouncilAgent', 'CouncilCarryoverAction', 'CouncilConfig', 'CouncilConfigInput', 'CouncilDevelopmentAction', 'CouncilExecutionCheck', 'CouncilOverview', 'CouncilReport']) {
      const generated = (schemas.members.find(node => node.name?.getText(declaration) === name) as ts.PropertySignature)?.type as ts.TypeLiteralNode;
      expect(generated, name).toBeDefined();
      const actual = propertiesOf(generated);
      expect(actual.map(node => node.name.getText(declaration)).sort(), name).toEqual(Object.keys(api.components.schemas[name].properties).sort());
      expect(actual.filter(node => !node.questionToken).map(node => node.name.getText(declaration)).sort(), name).toEqual([...(api.components.schemas[name].required ?? [])].sort());
    }
  });

  it('keeps original execution identities and review material without exposing frozen inputs', () => {
    const receipt = (schemas.members.find(node => node.name?.getText(declaration) === 'CouncilActionExecution') as ts.PropertySignature).type as ts.TypeLiteralNode;
    const properties = new Map(receipt.members.filter(ts.isPropertySignature).map(node => [node.name.getText(declaration), node]));
    for (const field of ['runId', 'runIds', 'schedulerReportId', 'planHash', 'diff', 'worktreeRef']) expect(properties.has(field), field).toBe(true);
    for (const field of ['sources', 'plan']) expect(properties.has(field), field).toBe(false);
    const states = (properties.get('state')!.type as ts.UnionTypeNode).types.map(node => (node as ts.LiteralTypeNode).literal as ts.StringLiteral).map(node => node.text);
    expect(states.sort()).toEqual([...api.components.schemas.CouncilActionExecution.properties.state.enum].sort());
    expect(api.components.schemas.CouncilConfigInput.properties.maxModelCalls.maximum).toBe(64);
  });
});
