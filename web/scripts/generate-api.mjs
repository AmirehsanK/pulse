import { readFile, writeFile } from "node:fs/promises";
import openapiTS, { astToString } from "openapi-typescript";
import { parse } from "yaml";

const source = new URL("../../contracts/openapi.yaml", import.meta.url);
const document = parse(await readFile(source, "utf8"));
const header = "// Generated from contracts/openapi.yaml by npm run api:generate. Do not edit.\n\n";

// The API supplies defaults on creation. A PATCH may send just one setting.
const types = await openapiTS(document, { defaultNonNullable: false });
await output("schema.d.ts", header + astToString(types));

function response(suffix) {
  const path = "/api/v1/monitors/{id}" + suffix;
  return document.paths[path].get.responses[200].content["application/json"];
}

const monitors = Object.fromEntries(
  Object.entries(response("").examples).map(([key, example]) => [key, example.value]),
);

const create = document.paths["/api/v1/monitors"].post.requestBody;
const patch = document.paths["/api/v1/monitors/{id}"].patch.requestBody;
const fixtures = [
  ["createMonitor", create.content["application/json"].example, "CreateMonitor"],
  ["updateMonitor", patch.content["application/json"].example, "UpdateMonitor"],
  ["monitors", monitors, "Record<string, Monitor>"],
  ["incidents", response("/incidents").example, "IncidentHistory"],
  ["checks", response("/checks").example, "CheckPage"],
];
await output(
  "fixtures.ts",
  header +
    'import type { CheckPage, CreateMonitor, IncidentHistory, Monitor, UpdateMonitor } from "./api";\n\n' +
    fixtures.map(([name, value, type]) =>
      `export const ${name} = ${JSON.stringify(value, null, 2)} satisfies ${type};\n`
    ).join("\n"),
);

async function output(name, text) {
  const file = new URL("../lib/" + name, import.meta.url);
  if (!process.argv.includes("--check")) {
    await writeFile(file, text);
    return;
  }
  const current = await readFile(file, "utf8").catch((error) => {
    if (error.code !== "ENOENT") throw error;
  });
  if (current !== text) {
    console.error(`lib/${name} is missing or out of date. Run npm run api:generate in web/.`);
    process.exitCode = 1;
  }
}
