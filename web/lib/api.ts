import type { operations } from "./schema";

export type SystemStatus = operations["getSystemStatus"]["responses"][200]["content"]["application/json"];
export type Monitor = operations["getMonitor"]["responses"][200]["content"]["application/json"];
export type MonitorStatus = Monitor["status"];
export type IncidentHistory = operations["listIncidents"]["responses"][200]["content"]["application/json"];
export type CheckPage = operations["listChecks"]["responses"][200]["content"]["application/json"];
export type CreateMonitor = operations["createMonitor"]["requestBody"]["content"]["application/json"];
export type UpdateMonitor = operations["updateMonitor"]["requestBody"]["content"]["application/json"];
export type CheckQuery = NonNullable<operations["listChecks"]["parameters"]["query"]>;
export type ErrorResponse = operations["getMonitor"]["responses"][400]["content"]["application/json"];
