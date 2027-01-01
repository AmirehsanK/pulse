// Generated from contracts/openapi.yaml by npm run api:generate. Do not edit.

export interface paths {
    "/health": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Check the API process independently of PostgreSQL */
        get: operations["health"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/v1/system/status": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Read check scheduling and API session diagnostics
         * @description Returns a fresh aggregate sample without probing targets or the broker.
         *     A connected API session does not prove that a worker is available.
         *     A delayed check does not establish its cause or change target status.
         *     Use GET /health for process liveness.
         */
        get: operations["getSystemStatus"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/internal/v1/checks/claim": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Lease one due check to a local worker
         * @description No request body. PostgreSQL assigns the oldest available scheduled check.
         *     A lease lasts for timeout_seconds plus ten seconds. After expiry the
         *     job ID and scheduled time stay fixed and the token changes.
         */
        post: operations["claimCheck"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/internal/v1/checks/{job}/result": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Commit a leased observation and any incident and notification changes
         * @description Send the original job ID and lease token. An identical retry is acknowledged
         *     without applying the observation a second time. The database supplies the
         *     check timestamp. The request size limit is 16 KiB.
         */
        post: operations["submitCheckResult"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/internal/v1/notifications/claim": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Lease one due Discord alert for 30 seconds
         * @description No body. Recovery waits until the opening alert is sent or failed.
         */
        post: operations["claimNotification"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/internal/v1/notifications/{id}/result": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** Record a delivery outcome under the current lease */
        post: operations["reportNotification"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/v1/monitors": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** List monitors in creation order */
        get: operations["listMonitors"];
        put?: never;
        /** Create a monitor in the unknown state */
        post: operations["createMonitor"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/v1/monitors/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["ID"];
            };
            cookie?: never;
        };
        /** Get the latest observation and active incident */
        get: operations["getMonitor"];
        put?: never;
        post?: never;
        /** Permanently delete a monitor and its jobs, history, incidents and alerts */
        delete: operations["deleteMonitor"];
        options?: never;
        head?: never;
        /** Update only the provided configuration fields */
        patch: operations["updateMonitor"];
        trace?: never;
    };
    "/api/v1/monitors/{id}/pause": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["ID"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** Stop scheduling and preserve any open incident */
        post: operations["pauseMonitor"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/v1/monitors/{id}/resume": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["ID"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** Resume a paused monitor as unknown and make it due immediately */
        post: operations["resumeMonitor"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/v1/monitors/{id}/incidents": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["ID"];
            };
            cookie?: never;
        };
        /** List open and resolved incidents in descending detection order */
        get: operations["listIncidents"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/v1/monitors/{id}/checks": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["ID"];
            };
            cookie?: never;
        };
        /** List observations by descending job ID */
        get: operations["listChecks"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
}
export type webhooks = Record<string, never>;
export interface components {
    schemas: {
        SystemStatus: {
            /**
             * Format: date-time
             * @description UTC time when the API assembled the response.
             */
            sampled_at: string;
            /** @enum {string} */
            transport: "http" | "rabbitmq";
            /**
             * @description Whether the schedule query succeeded.
             * @enum {string}
             */
            database: "available" | "unavailable";
            /**
             * @description Open publisher channel with confirms enabled. Inapplicable in HTTP mode.
             * @enum {string}
             */
            scheduler_publisher: "connected" | "disconnected" | "not_applicable";
            /**
             * @description Open result channel with a registered consumer. Inapplicable in HTTP mode.
             * @enum {string}
             */
            result_consumer: "connected" | "disconnected" | "not_applicable";
            /**
             * Format: int64
             * @description Number of non-paused monitors.
             */
            enabled_monitors: number | null;
            /**
             * Format: int64
             * @description Enabled monitors past the stale deadline including overdue first checks.
             */
            overdue_monitors: number | null;
            /**
             * Format: int64
             * @description Whole seconds past the earliest overdue deadline. Zero when none are overdue or less than a second has elapsed.
             */
            oldest_overdue_seconds: number | null;
        };
        /** @description Up to 16 KiB of JSON. Timeout must be shorter than the interval. Defaults apply only on creation. */
        Config: {
            name?: string;
            /**
             * Format: uri
             * @description Allowed HTTP or HTTPS target without credentials or fragments
             */
            url?: string;
            /**
             * Format: int32
             * @default 30
             */
            interval_seconds?: number;
            /**
             * Format: int32
             * @default 5
             */
            timeout_seconds?: number;
            /** @default 200 */
            expected_status?: number;
            /**
             * Format: int32
             * @default 3
             */
            failure_threshold?: number;
        };
        Lease: {
            /** Format: int64 */
            job_id: number;
            /** Format: uuid */
            monitor_id: string;
            /** Format: date-time */
            scheduled_at: string;
            /** Format: uuid */
            lease_token: string;
            /** Format: date-time */
            lease_expires_at: string;
            config: WithRequired<components["schemas"]["Config"], "name" | "url" | "interval_seconds" | "timeout_seconds" | "expected_status" | "failure_threshold">;
        };
        Monitor: {
            /** Format: uuid */
            id: string;
            name: string;
            /** Format: uri */
            url: string;
            interval_seconds: number;
            timeout_seconds: number;
            expected_status: number;
            failure_threshold: number;
            /** @enum {string} */
            status: "unknown" | "up" | "degraded" | "down" | "paused";
            consecutive_failures: number;
            /** Format: date-time */
            last_checked_at: string | null;
            last_http_status: number | null;
            latency_ms: number | null;
            /** Format: uuid */
            active_incident_id: string | null;
            /** @description True for an enabled monitor when database time is strictly later than the next scheduled check plus one interval and the timeout. This includes the first check. Missing results do not change status or count as failures. */
            stale: boolean;
        };
        /**
         * @description Success requires the configured HTTP status and no error message.
         *     Failure requires a different HTTP status or a transport error message.
         *     A timeout has no HTTP status. Omit missing measurements or use null.
         */
        Result: {
            /** Format: uuid */
            lease_token: string;
            /** @enum {string} */
            outcome: "success" | "failure" | "timeout";
            http_status?: number | null;
            /** Format: int32 */
            latency_ms?: number | null;
            error_message?: string | null;
        };
        Incident: {
            /** Format: uuid */
            id: string;
            /** Format: uuid */
            monitor_id: string;
            /**
             * Format: date-time
             * @description First failed result in this streak
             */
            first_failure_at: string;
            /**
             * Format: date-time
             * @description Failure that reached the configured threshold
             */
            opened_at: string;
            /**
             * Format: date-time
             * @description First success after detection or null while open
             */
            resolved_at: string | null;
            reason: string;
        };
        Check: {
            /** Format: int64 */
            job_id: number;
            /** Format: date-time */
            checked_at: string;
            /** @enum {string} */
            outcome: "success" | "failure" | "timeout";
            http_status: number | null;
            latency_ms: number | null;
            error_message: string | null;
        };
    };
    responses: {
        /** @description Current monitor after the requested change */
        Updated: {
            headers: {
                [name: string]: unknown;
            };
            content: {
                "application/json": components["schemas"]["Monitor"];
            };
        };
        /** @description Invalid input (400), unknown monitor (404), database operation failed (500) or database not configured (503) */
        Error: {
            headers: {
                [name: string]: unknown;
            };
            content: {
                "application/json": {
                    error: string;
                };
            };
        };
    };
    parameters: {
        ID: string;
    };
    requestBodies: never;
    headers: never;
    pathItems: never;
}
export type $defs = Record<string, never>;
export interface operations {
    health: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The process is responding */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": {
                        /** @enum {string} */
                        status: "ok";
                    };
                };
            };
        };
    };
    getSystemStatus: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /**
             * @description Full or partial sample. When PostgreSQL is unconfigured, unavailable
             *     or exceeds the one-second query budget, database is unavailable and
             *     all three measurements are null. Session state remains independent.
             */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["SystemStatus"];
                };
            };
        };
    };
    claimCheck: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The worker owns this check until expiry or cancellation. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    /**
                     * @example {
                     *       "job_id": 48,
                     *       "monitor_id": "a171cd2b-f496-4901-afcc-7573a21c5b40",
                     *       "scheduled_at": "2026-01-01T12:01:30Z",
                     *       "lease_token": "98cf8c33-e553-42dc-9688-67c4cd860e93",
                     *       "lease_expires_at": "2026-01-01T12:01:45Z",
                     *       "config": {
                     *         "name": "Checkout API",
                     *         "url": "https://checkout.example.com/health",
                     *         "interval_seconds": 30,
                     *         "timeout_seconds": 5,
                     *         "expected_status": 200,
                     *         "failure_threshold": 3
                     *       }
                     *     }
                     */
                    "application/json": components["schemas"]["Lease"];
                };
            };
            /** @description No available job. Back off before retrying. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            503: components["responses"]["Error"];
            default: components["responses"]["Error"];
        };
    };
    submitCheckResult: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                job: number;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["Result"];
            };
        };
        responses: {
            /** @description Observation committed or matching result already recorded */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["Error"];
            /** @description Unknown job, inactive or replaced lease, or different observation for a completed job */
            409: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": {
                        error: string;
                    };
                };
            };
            503: components["responses"]["Error"];
            default: components["responses"]["Error"];
        };
    };
    claimNotification: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description A delivery attempt with its own lease token */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": {
                        /** Format: uuid */
                        id: string;
                        /** Format: uuid */
                        lease_token: string;
                        /** Format: date-time */
                        lease_expires_at: string;
                        monitor: string;
                        /** @enum {string} */
                        event_type: "incident.opened" | "incident.resolved";
                        /** Format: date-time */
                        occurred_at: string;
                        /** Format: date-time */
                        first_failure_at: string;
                        reason: string;
                    };
                };
            };
            /** @description No due alert */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            default: components["responses"]["Error"];
        };
    };
    reportNotification: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": {
                    /** Format: uuid */
                    lease_token: string;
                    /** @enum {string} */
                    outcome: "sent" | "retry" | "failed";
                    /**
                     * Format: int32
                     * @description Optional minimum delay for a retry. Omit for other outcomes.
                     */
                    retry_after_seconds?: number;
                };
            };
        };
        responses: {
            /** @description Report recorded or successful acknowledgment repeated */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["Error"];
            409: components["responses"]["Error"];
            default: components["responses"]["Error"];
        };
    };
    listMonitors: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description All monitors */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Monitor"][];
                };
            };
            default: components["responses"]["Error"];
        };
    };
    createMonitor: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                /**
                 * @example {
                 *       "name": "Checkout API",
                 *       "url": "https://checkout.example.com/health"
                 *     }
                 */
                "application/json": WithRequired<components["schemas"]["Config"], "name" | "url">;
            };
        };
        responses: {
            /** @description Monitor created */
            201: {
                headers: {
                    /** @description Relative path of the new monitor */
                    Location?: string;
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Monitor"];
                };
            };
            400: components["responses"]["Error"];
            default: components["responses"]["Error"];
        };
    };
    getMonitor: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["ID"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Monitor snapshot */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Monitor"];
                };
            };
            400: components["responses"]["Error"];
            404: components["responses"]["Error"];
            default: components["responses"]["Error"];
        };
    };
    deleteMonitor: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["ID"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Monitor deleted */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["Error"];
            404: components["responses"]["Error"];
            default: components["responses"]["Error"];
        };
    };
    updateMonitor: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["ID"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                /**
                 * @example {
                 *       "interval_seconds": 45
                 *     }
                 */
                "application/json": components["schemas"]["Config"];
            };
        };
        responses: {
            200: components["responses"]["Updated"];
            400: components["responses"]["Error"];
            404: components["responses"]["Error"];
            default: components["responses"]["Error"];
        };
    };
    pauseMonitor: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["ID"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: components["responses"]["Updated"];
            400: components["responses"]["Error"];
            404: components["responses"]["Error"];
            default: components["responses"]["Error"];
        };
    };
    resumeMonitor: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["ID"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: components["responses"]["Updated"];
            400: components["responses"]["Error"];
            404: components["responses"]["Error"];
            default: components["responses"]["Error"];
        };
    };
    listIncidents: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["ID"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description All incidents for the monitor, newest first */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    /**
                     * @example [
                     *       {
                     *         "id": "3594d957-e3b4-4a05-acf3-1ad9c4a99fd7",
                     *         "monitor_id": "a171cd2b-f496-4901-afcc-7573a21c5b40",
                     *         "first_failure_at": "2026-01-01T12:00:30Z",
                     *         "opened_at": "2026-01-01T12:01:30Z",
                     *         "resolved_at": "2026-01-01T12:02:30Z",
                     *         "reason": "HTTP 503"
                     *       }
                     *     ]
                     */
                    "application/json": components["schemas"]["Incident"][];
                };
            };
            400: components["responses"]["Error"];
            404: components["responses"]["Error"];
            default: components["responses"]["Error"];
        };
    };
    listChecks: {
        parameters: {
            query?: {
                limit?: number;
                /** @description Exclusive job ID from the previous page's next_before */
                before?: number;
            };
            header?: never;
            path: {
                id: components["parameters"]["ID"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description One page, including a null next_before on the last page */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    /**
                     * @example {
                     *       "checks": [
                     *         {
                     *           "job_id": 48,
                     *           "checked_at": "2026-01-01T12:01:30Z",
                     *           "outcome": "timeout",
                     *           "http_status": null,
                     *           "latency_ms": null,
                     *           "error_message": "Request deadline exceeded"
                     *         }
                     *       ],
                     *       "next_before": null
                     *     }
                     */
                    "application/json": {
                        checks: components["schemas"]["Check"][];
                        /** Format: int64 */
                        next_before: number | null;
                    };
                };
            };
            400: components["responses"]["Error"];
            404: components["responses"]["Error"];
            default: components["responses"]["Error"];
        };
    };
}
type WithRequired<T, K extends keyof T> = T & {
    [P in K]-?: T[P];
};
