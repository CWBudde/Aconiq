/**
 * Generated from the local API's OpenAPI document. Do not edit.
 *
 * Source of truth: backend/internal/api/httpv1/openapi.go
 * Regenerate:      bun run generate:api   (or: just fe-api-check to verify)
 *
 * `src/api/client.ts` re-exports the schemas below under the names the app
 * uses, and is where the hand-written parts of the contract live — the two
 * shapes this document cannot express are documented there.
 */

export interface paths {
    "/api/v1/artifacts/{id}/content": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Artifact file content */
        get: operations["getArtifactContent"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/v1/events": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Server-sent event stream
         * @description SSE stream emitting `heartbeat` and `project_status` events. Reconnect interval is 3 s.
         */
        get: operations["streamEvents"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/v1/facades/elevation": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Unfold a building into its facades, storeys and windows
         * @description Answers what the elevation view draws for one building of the model in the body: each canonical edge in canonical order, with its key's endpoints in the request's `crs` and its length in metres; the storeys' slab heights facade receiver mode places at; and the window features keyed to each edge, with what validation finds about them. A window keyed to the building whose key no longer names one of its edges as it is (`window.facade.moved`) is listed under `detached` instead. A window whose `building_ref` names no building of the model (`window.facade.unresolved`) is in no building's elevation: nothing says which building it meant, and the validation report lists it. Like `/api/v1/transform` it reads no project and writes nothing, so it answers for the model a client holds, saved or not. The browser's WebAssembly kernel answers the same question from the same Go code (`aconiq.facadeElevation`).
         */
        post: operations["facadeElevation"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/v1/facades/rectify": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Rectify a facade photo onto the facade's frame
         * @description Solves the homography that maps a photo of a facade onto the facade's frame, from four point pairs: the facade's corners as clicked in the photo (pixels, y running down) and where they are on the facade (`u` and `z` in metres). The elevation view draws the photo with it, and a window drawn over the photo records the pairs and the photo's SHA-256 as its evidence, never the photo. It is the solve window validation checks that evidence with, so the same pairs always give the same matrix. It reads no project and writes nothing. The browser's WebAssembly kernel answers from the same Go code (`aconiq.rectifyFacade`).
         */
        post: operations["rectifyFacade"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/v1/facades/window": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Place a window drawn or moved in a facade elevation
         * @description Turns a window given in its facade's frame — the building, the canonical part, ring and edge `/api/v1/facades/elevation` listed, and the rectangle — into the window feature the model stores: its facade key with `from` / `to` in the request's `crs`, and a Point at its centre. It is the placement `aconiq import --windows` makes, and refuses what that refuses. It reads no project and writes nothing: the client puts the feature in its model and saves it. The browser's WebAssembly kernel answers from the same Go code (`aconiq.placeWindow`).
         */
        post: operations["placeFacadeWindow"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/v1/facades/windows": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Add windows proposed from an image to the saved model
         * @description Places each window as `/api/v1/facades/window` does and adds it to the project's saved model, as a compare-and-write against `expected_hash` (P18 D2). It is the write `aconiq mcp`'s `propose_windows` serves for an agent that read the windows off an image. A proposal is `proposed` and not `sensitive` — confirming a window or marking its room schutzbedürftig is a person's act — and carries at least one `evidence` entry naming the image: `kind` (orthophoto, oblique, street-level, site-photo, plan or citygml-lod3), `source_id` and `content_sha256`. Each entry is stamped with `transmission_basis`. Only new ids are added: a window the model already holds, reviewed or not, is never replaced. Nothing is corrected; the first proposal that breaks a rule refuses them all, and nothing is written.
         */
        post: operations["proposeFacadeWindows"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/v1/health": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Health check */
        get: operations["getHealth"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/v1/import/lgln": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Import LGLN LoD2 buildings for a WGS84 bounding box
         * @description Finds the LGLN Niedersachsen LoD2 CityGML tiles intersecting the box, downloads them into .noise/cache/lgln (reused on the next request), and answers with one building per CityGML Building or BuildingPart whose footprint centroid lies in the box, in EPSG:4326. Nothing is saved to the model.
         */
        post: operations["importLGLN"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/v1/import/osm": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** Import OSM data for a WGS84 bounding box */
        post: operations["importOSM"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/v1/import/terrain": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Import a GeoTIFF terrain model
         * @description Validates the GeoTIFF and replaces `.noise/model/terrain.tif`, registering it as the terrain artifact `aconiq run` reads — the same write `aconiq import --terrain` makes. With `expected_hash` the replace is a compare-and-write, atomic with the write. The raster has to be in the project's CRS: a file that names another is refused, and one that names none is taken to be in it.
         */
        post: operations["importTerrain"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/v1/model": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Read the project model
         * @description Returns the normalized model `.noise/model/model.normalized.geojson` holds, together with its hash. Without `crs` the stored bytes are returned untouched, so the payload is exactly what the hash is a receipt for; with `crs` every coordinate is reprojected into that CRS first and `crs` in the response names what the coordinates are actually in. The hash is unchanged by the reprojection: it always describes the stored file.
         */
        get: operations["getModel"];
        put?: never;
        /**
         * Replace the project model
         * @description Accepts a GeoJSON FeatureCollection in the v1 input schema — the same document `aconiq import --input` takes — normalises it into the project CRS, validates it and writes `.noise/model/model.normalized.geojson`, the model dump and the validation report, registering the three as project artifacts. The previous model is replaced. `aconiq run` and `POST /api/v1/runs` read the normalized model from there by default. With `expected_hash` the save is a compare-and-write: it replaces the model only if the stored one still has that hash, and the check is atomic with the write.
         */
        post: operations["saveModel"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/v1/openapi.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** OpenAPI v1 document */
        get: operations["getOpenAPI"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/v1/project/status": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Project status */
        get: operations["getProjectStatus"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/v1/runs": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** List runs (most recent first) */
        get: operations["listRuns"];
        put?: never;
        /**
         * Start a run
         * @description Starts `aconiq run` under a run id the server mints, and answers `202` as soon as the run's row is in the manifest — normally within milliseconds, long before it has computed anything. The run is the server's, not the request's: closing the connection does not stop it. Poll `GET /api/v1/runs/{id}` (named in `Location`) for its status and progress, and stop it with `POST /api/v1/runs/{id}/cancel`. A run the command refuses before it creates a row — an unknown standard, a bad parameter — is still answered synchronously, with `400`.
         */
        post: operations["createRun"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/v1/runs/estimate": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Estimate what a run would cost in time
         * @description Runs `aconiq run --estimate` with the request a `POST /api/v1/runs` would take: the run's pipeline up to its prepared scene, then a probe of a few seconds that times a stratified sample of at most 16 receivers and, for each, a sample of its own work units (for `rls19-road` its (source, Teilstück) pairs, for `iso9613` its source→receiver paths, for `schall03` its line-source walks or, on the preview chain, its sources). No run is created and the manifest is not written. The request is refused where the run would be, in the run's words. A standard that has no probe answers `200` with `available: false` and a `reason`. Closing the connection stops the probe, and so does a newer estimate request: the server takes one at a time.
         */
        post: operations["estimateRun"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/v1/runs/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** One run, with its progress while it computes */
        get: operations["getRun"];
        put?: never;
        post?: never;
        /**
         * Delete a run
         * @description Removes the run from the manifest, drops every artifact ref belonging to it, and deletes `.noise/runs/{id}/`. Export bundles under `.noise/exports/` are deliberately kept on disk — a bundle may already have been delivered — and the ones whose refs were dropped are listed in `retained_paths`. A run that is still `pending` or `running` is refused: its directory is being written.
         */
        delete: operations["deleteRun"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/v1/runs/{id}/cancel": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Stop a running run
         * @description Interrupts the `aconiq run` process computing the run. It stops at its next check — before every Teilstück for `rls19-road`, between receivers for the other standards — and records the run as `failed`, with `run cancelled` in its log; a process still busy ten seconds later is killed and the server records the same. The answer comes before either, so the run usually still reads `running` in it — poll `GET /api/v1/runs/{id}` for the end. Only a run this server started can be stopped here.
         */
        post: operations["cancelRun"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/v1/runs/{id}/contours": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Contour lines for a run's result raster
         * @description Generates ISO-band contours from the run's result raster, in the CRS asked for. Every band the raster carries is returned in one response, told apart by `band_name`; a client showing one band filters rather than asking again. The response is a JSON envelope and not a GeoJSON FeatureCollection because RFC 7946 fixes GeoJSON to WGS84 and so cannot declare the CRS these coordinates are actually in. Only a run computed over a grid has a raster: a run over individually placed receivers is refused with `run_has_no_raster`.
         */
        get: operations["getRunContours"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/v1/runs/{id}/log": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Run log lines */
        get: operations["getRunLog"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/v1/runs/{id}/provenance": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * A run's provenance.json
         * @description Returns `.noise/runs/<id>/provenance.json` byte for byte, as the run wrote it: the standard it resolved, its parameters, the input hashes, the standard-data digest and the tool that produced it. It is never re-encoded, so a field an older or newer build wrote is served too.
         */
        get: operations["getRunProvenance"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/v1/sources/review": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Settle which of a run's sources it would compute
         * @description Answers which of the model's sources a run of `standard_id` with `params` computes, as `aconiq run` settles it on the model it loads (P18 E2): the `rejected` sources it leaves out (`excluded_ids`), the sources it leaves out as another standard's (`left_out_ids` — under `rls19-road` the rail sources, under a `schall03` run whose `schall03_engine` resolves to the normative chain the roads, plants and flight tracks), and how many `proposed` sources it computes (`proposed_count`); a proposed source it leaves out is neither counted there nor gated, and is counted apart (`left_out_proposed_count`), since the model still holds it. A normative run over a proposed source it computes is refused unless `allow_unconfirmed` is set, and a source the run can neither compute nor leave out — one marked as both road and rail under `rls19-road` — is refused ahead of that, in the run's words. The run dialog asks it with `allow_unconfirmed` set, so it gates the run on the count. It reads the standard from the server's registry and nothing from the project, and writes nothing. The browser's WebAssembly kernel answers from the same Go code (`aconiq.reviewSources`).
         */
        post: operations["reviewSources"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/v1/sources/split-road": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Split a road source into a feature per direction group
         * @description Splits one road source (`kind: source`, `source_type: line`, a LineString) into two features, `<id>-forward` and `<id>-backward` (P18 E1). Each sits at the centre of its own carriageway, the reference line RLS-19 offsets a source from by its `lane_count`: the forward group to the right of the digitised direction by `forward_lanes` × 3.5 m / 2, the backward group along the reversed line, to the right of its own travel by `backward_lanes` × 3.5 m / 2, with the offset the run applies to a source line. z values and `centerline_elevations` follow their vertices. Each half copies the road's properties without `lanes`, `lane_count` and `evidence`, and sets `lane_count`, `split_from` and `review_status: proposed`; every `traffic_*` count is divided by `forward_share` so the two sum back to the road's, and `inherited_traffic_share` gives each half the same share of the counts the road leaves to the run's defaults. It reads no project and writes nothing: the client replaces the road with the two features, attaches their evidence, and saves. The browser's WebAssembly kernel answers from the same Go code (`aconiq.splitRoad`).
         */
        post: operations["splitRoad"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/v1/standards": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** List available noise standards */
        get: operations["listStandards"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/v1/transform": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Project a batch of coordinates between two CRS
         * @description Projects a flat, interleaved batch of coordinates. It reads no project and writes nothing, so it answers before `aconiq init` has run. `target_crs: "auto"` makes the same decision `aconiq run` makes — a geographic model goes into the ETRS89 / UTM zone its centre falls in, a projected one is left where it is — so a client cannot place a model where `aconiq run` would refuse to compute it. The result is a projection *of* a model, never a source *for* one: a client that draws with it must not write the projected coordinates back into the stored model.
         */
        post: operations["transformCoordinates"];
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
        APIError: {
            code: string;
            details?: {
                [key: string]: unknown;
            };
            hint?: string;
            message: string;
        };
        /** @description One open run in `ProjectStatusResponse.active_runs`: the status stream carries every one of them, so a client can follow concurrent runs without polling for them. */
        ActiveRunStatus: {
            id: string;
            progress?: components["schemas"]["RunProgress"];
            standard_id: string;
            status: string;
        };
        ArtifactRef: {
            /** Format: date-time */
            created_at: string;
            id: string;
            kind: string;
            path: string;
        };
        ContourLine: {
            /** @description The raster band the line came from, e.g. `Lden`. */
            band_name: string;
            /** @description The dB level this line traces. */
            level: number;
            /** @description Vertices as [x, y] pairs in the response's `crs` — nested pairs here, unlike the flat batch /api/v1/transform takes. */
            points: number[][];
        };
        ContourResult: {
            /** @description The CRS the coordinates are actually in. Always present: a consumer handed bare lines guesses WGS84, which for a metric run puts the site in the wrong hemisphere. */
            crs: string;
            /** @description The dB step the contours were generated at, echoed because the caller may have omitted it and taken the default. */
            interval: number;
            /** @description Every band's contours in one list, told apart by `band_name`. Empty rather than null. */
            lines: components["schemas"]["ContourLine"][];
        };
        CreateRunRequest: {
            /**
             * @description Required for a normative run over facade receivers that are still proposed or whose slab height is assumed, or over sources that are still proposed; their counts are then stamped into provenance, the run summary and the report.
             * @default false
             */
            allow_unconfirmed?: boolean;
            /**
             * @description Required for scaffold-tier standards: they carry no normative coefficients, their base levels are invented and they have no octave bands, so a run must acknowledge that before it may emit levels. Requests without it are rejected with error code experimental_opt_in_required.
             * @default false
             */
            experimental?: boolean;
            /** @description Buildings that carry facade receivers, each a model building feature id or "<street> <number>" as its addr:street and addr:housenumber spell it (compared without case and extra spaces; an address shared by two buildings is refused). Required with receiver_mode facade. */
            facade_buildings?: string[];
            /**
             * @description Also place facade receivers on courtyard (inner-ring) facades.
             * @default false
             */
            facade_include_courtyard?: boolean;
            /** @description Station spacing along each facade, in metres. Required with receiver_mode facade; there is no default. */
            facade_spacing_m?: number;
            input_paths?: string[];
            model_path?: string;
            params?: {
                [key: string]: string;
            };
            /**
             * @description facade generates receivers on the facades of facade_buildings, at the placement rule of the standard (rls19-road and schall03 only).
             * @enum {string}
             */
            receiver_mode?: "auto-grid" | "custom" | "facade";
            scenario_id?: string;
            standard_id?: string;
            standard_profile?: string;
            standard_version?: string;
        };
        DeleteRunResponse: {
            /** @description Project-relative paths that were deleted. Always present, empty rather than null. */
            removed_paths: string[];
            /** @description Files whose manifest refs were dropped but whose bytes were deliberately left in place — export bundles. Always present, empty rather than null. */
            retained_paths: string[];
            run_id: string;
        };
        ElevationWindow: {
            /** @description What validation reports about the window. */
            findings: {
                code: string;
                /** @description The facade of the building `feature_id` names, for a finding about one facade. */
                facade?: {
                    edge: number;
                    part: number;
                    ring: number;
                };
                feature_id?: string;
                /** @enum {string} */
                level: "error" | "warning";
                message: string;
                /** @description The values `message` interpolates, by name, for a client that words the finding itself; absent when there are none. Numbers are raw, with their unit in the name (`_m`). `field` is the property the finding is about, and `reason` is English text to show as it is. */
                params?: {
                    [key: string]: string | number | boolean;
                };
            }[];
            id: string;
            /** @description The window's centre stands on a party wall of its facade, where facade mode places no point: a facade run over that facade refuses it while it is sensitive and not rejected. */
            on_party_wall: boolean;
            /** @enum {string} */
            review_status: "proposed" | "confirmed" | "rejected";
            sensitive: boolean;
            window: components["schemas"]["FacadeWindowFrame"];
        };
        ErrorEnvelope: {
            error: components["schemas"]["APIError"];
        };
        /** @description A duration range in seconds: a point estimate and the band the probe's own spread and sampling error put around it, widened for what a few seconds of probing cannot see (clock frequency, other load, parallel efficiency). */
        EstimateBand: {
            /** @description Seconds */
            estimate: number;
            /** @description Seconds */
            high: number;
            /** @description Seconds */
            low: number;
        };
        FacadeElevation: {
            /** @description An inner ring's edge. */
            courtyard: boolean;
            edge: number;
            /** @description The bearing the facade faces, its outward normal, in degrees clockwise from grid north in `crs`, in [0, 360). */
            facing_deg: number;
            /** @description What validation reports about this facade, such as `facade.windows.no_candidate`: windows on a facade another building stands against from end to end, where facade mode places no point. A review flag; it refuses neither a save nor a facade run. */
            findings: {
                code: string;
                /** @description The facade of the building `feature_id` names, for a finding about one facade. */
                facade?: {
                    edge: number;
                    part: number;
                    ring: number;
                };
                feature_id?: string;
                /** @enum {string} */
                level: "error" | "warning";
                message: string;
                /** @description The values `message` interpolates, by name, for a client that words the finding itself; absent when there are none. Numbers are raw, with their unit in the name (`_m`). `field` is the property the finding is about, and `reason` is English text to show as it is. */
                params?: {
                    [key: string]: string | number | boolean;
                };
            }[];
            from: number[];
            length_m: number;
            part: number;
            /** @description The stretches, in metres along the facade, another building of the model stands against: facade mode places no point there, and a facade run over the facade refuses a sensitive window whose centre is on one. */
            party_walls: {
                from_um: number;
                to_um: number;
            }[];
            ring: number;
            to: number[];
            windows: components["schemas"]["ElevationWindow"][];
        };
        FacadeElevationRequest: {
            /** @description The building's feature id. */
            building: string;
            /** @description CRS the model's coordinates are in. Send the compute CRS a facade run would use, so the facades are the edges its keys are numbered on. */
            crs: string;
            /** @description A GeoJSON FeatureCollection in the v1 model schema, holding the building, its windows, and every building that could stand against it, which decide its party walls. */
            model: Record<string, never>;
        };
        FacadeElevationResponse: {
            building_ref: string;
            /** @description The windows keyed to this building whose key names no edge of it as it is now (`window.facade.moved`). */
            detached: components["schemas"]["ElevationWindow"][];
            facades: components["schemas"]["FacadeElevation"][];
            /** @description What validation reports about the building as a whole, such as `building.levels.disagrees`: a storey count its windows or its height disagree with. A review flag; it refuses neither a save nor a facade run. */
            findings: {
                code: string;
                /** @description The facade of the building `feature_id` names, for a finding about one facade. */
                facade?: {
                    edge: number;
                    part: number;
                    ring: number;
                };
                feature_id?: string;
                /** @enum {string} */
                level: "error" | "warning";
                message: string;
                /** @description The values `message` interpolates, by name, for a client that words the finding itself; absent when there are none. Numbers are raw, with their unit in the name (`_m`). `field` is the property the finding is about, and `reason` is English text to show as it is. */
                params?: {
                    [key: string]: string | number | boolean;
                };
            }[];
            height_m: number;
            /** @description `building:levels`, absent when the building states no positive integer count. */
            levels?: number;
            /** @enum {string} */
            slab_height_source: "measured" | "levels" | "assumed";
            /** @description Each storey's ceiling slab above the ground, ground floor first. */
            slab_heights_m: number[];
        };
        /** @description The window's rectangle in its facade's frame, in metres. */
        FacadeWindowFrame: {
            height_m: number;
            sill_z_m: number;
            u_m: number;
            width_m: number;
        };
        HealthResponse: {
            status: string;
            /** Format: date-time */
            time: string;
            version: string;
        };
        ImportLGLNRequest: {
            east: number;
            north: number;
            south: number;
            west: number;
        };
        ImportLGLNResponse: {
            /** @description Source note the licence (CC BY 4.0) requires wherever the buildings are shown. */
            attribution: string;
            /** @description Named CRS of the feature coordinates; always `EPSG:4326` (longitude, latitude). */
            crs: {
                properties: {
                    /** @enum {string} */
                    name: "EPSG:4326";
                };
                /** @enum {string} */
                type: "name";
            };
            features: Record<string, never>[];
            /** @description Buildings the parser left out, counted by reason. */
            skipped: {
                [key: string]: number;
            };
            tiles: {
                /** Format: date */
                date: string;
                id: string;
            }[];
            /** @enum {string} */
            type: "FeatureCollection";
        };
        ImportOSMRequest: {
            east: number;
            north: number;
            /**
             * Format: uri
             * @description Optional Overpass server. It arrives in a request body, so it is constrained rather than trusted: https only, and only a known Overpass host. Anything else is refused with error code `overpass_endpoint_not_allowed`, whose details.allowed_hosts lists what is accepted. Omit it to use the default server.
             * @example https://lz4.overpass-api.de/api/interpreter
             * @example https://maps.mail.ru/api/interpreter
             * @example https://overpass-api.de/api/interpreter
             * @example https://overpass.kumi.systems/api/interpreter
             * @example https://overpass.openstreetmap.fr/api/interpreter
             * @example https://overpass.openstreetmap.ru/api/interpreter
             * @example https://overpass.osm.ch/api/interpreter
             * @example https://z.overpass-api.de/api/interpreter
             */
            overpass_endpoint?: string;
            south: number;
            west: number;
        };
        LastRunStatus: {
            /**
             * @description Which assessment question the standard answers: `planning` for an individual project's approval case, `mapping` for area-wide strategic noise mapping. The two are not interchangeable, so a result carries the context it was produced under.
             * @enum {string}
             */
            context?: "planning" | "mapping";
            /** Format: date-time */
            finished_at: string;
            id: string;
            profile?: string;
            progress?: components["schemas"]["RunProgress"];
            standard_id: string;
            /** Format: date-time */
            started_at: string;
            status: string;
            version: string;
        };
        ModelResponse: {
            /** @description The CRS the returned coordinates are in — the requested one, or the project CRS when none was requested. Stated rather than inferred. */
            crs: string;
            feature_count: number;
            /** @description SHA-256 of the stored normalized model, as bare lowercase hex — the spelling provenance.json uses for input hashes. It is a receipt issued by the server: keep the value you were handed and compare it as a string. Do not recompute it from a model you hold, because a re-serialised model is not the same bytes. */
            hash: string;
            /** @description The normalized GeoJSON FeatureCollection. Returned verbatim from disk unless `crs` asked for a reprojection. */
            model: Record<string, never>;
            /** @description The project's own CRS */
            project_crs: string;
        };
        ModelSaveRequest: {
            /** @description CRS of the model's coordinates, e.g. `EPSG:4326` for coordinates drawn on a web map. Like `aconiq import --input-crs`: when it differs from the project CRS every coordinate is reprojected; when omitted the coordinates are taken to be in the project CRS already. A feature that arrives, after reprojection, within 1 µm of the stored feature with its id keeps the stored coordinates, and so does its facade's `from` / `to`, so a round trip through the map renumbers no facade key. */
            crs?: string;
            /** @description Replace the model only if the stored one still has this SHA-256 — the hash the project status reports — or, as `none`, only if there is none. A mismatch is answered with 409 `hash_mismatch` and nothing is written. Omit it to replace unconditionally. */
            expected_hash?: string;
            /** @description GeoJSON FeatureCollection in the v1 input schema (docs/geojson-schema-v1.md): features carry `kind` = source | building | barrier | receiver | calc-area | ground-zone. */
            model: Record<string, never>;
        };
        ModelSaveResponse: {
            /** @description Project-relative path of the model dump */
            dump_path: string;
            feature_count: number;
            /** @description SHA-256 of the stored normalized model, as bare lowercase hex — the spelling provenance.json uses for input hashes. It is a receipt issued by the server: keep the value you were handed and compare it as a string. Do not recompute it from a model you hold, because a re-serialised model is not the same bytes. */
            hash: string;
            /** @description Project-relative path of the normalized GeoJSON */
            normalized_path: string;
            /** @description Project-relative path of the validation report */
            validation_report_path: string;
            /** @description Validation warnings. The model was written despite them. */
            warnings: components["schemas"]["ValidationIssue"][];
        };
        ParameterDefinition: {
            default_value?: string;
            description?: string;
            enum?: string[];
            /** @enum {string} */
            kind: "string" | "bool" | "int" | "float";
            max?: number;
            min?: number;
            name: string;
            required: boolean;
            /** @description Physical unit of the value as a short symbol (m, km/h, dB, dB/km, 1/h, 1/km, %, °C, °). Absent when the parameter is dimensionless or not numeric. */
            unit?: string;
        };
        PhotoTransform: {
            /** @description Where those corners are in the facade's frame: `u` along the facade and `z` above its base, in metres. */
            facade_points: number[][];
            /** @description The facade's corners in the photo, in pixels with y running down: bottom-left, bottom-right, top-right, top-left, seen from outside. */
            image_points: number[][];
        };
        PlaceWindowRequest: {
            /** @description CRS the model's coordinates are in: the one the elevation was asked in. */
            crs: string;
            /** @description A GeoJSON FeatureCollection in the v1 model schema, holding the window's building. */
            model: Record<string, never>;
            window: components["schemas"]["WindowPlacement"];
        };
        PlaceWindowResponse: {
            /** @description The window feature: `kind: window`, its `facade` key and `window` frame, `sensitive` and `review_status`, and a Point geometry at its centre, in the request's `crs`. */
            feature: Record<string, never>;
        };
        ProfileInfo: {
            name: string;
            parameters: components["schemas"]["ParameterDefinition"][];
            supported_indicators: string[];
            supported_source_types: string[];
        };
        /** @description The saved model's receipt. Absent until a model has been saved. A client that kept the hash POST /api/v1/model returned compares the two as strings to learn whether its local draft is still the project's model, without fetching anything. */
        ProjectModelStatus: {
            /** @description SHA-256 of the stored normalized model, as bare lowercase hex — the spelling provenance.json uses for input hashes. It is a receipt issued by the server: keep the value you were handed and compare it as a string. Do not recompute it from a model you hold, because a re-serialised model is not the same bytes. */
            hash: string;
            /**
             * Format: date-time
             * @description When the model artifact was last written
             */
            updated_at: string;
        };
        ProjectStatusResponse: {
            /** @description Every pending or running run, in manifest order; absent while none is open */
            active_runs?: components["schemas"]["ActiveRunStatus"][];
            crs: string;
            last_run?: components["schemas"]["LastRunStatus"];
            manifest_version: number;
            model?: components["schemas"]["ProjectModelStatus"];
            name: string;
            project_id: string;
            project_path: string;
            run_count: number;
            scenario_count: number;
            terrain?: components["schemas"]["ProjectTerrainStatus"];
        };
        /** @description The imported terrain's receipt. Absent until a terrain has been imported. The hash is the `expected_hash` a replace through POST /api/v1/import/terrain sends back; with the member absent, that value is `none`. */
        ProjectTerrainStatus: {
            /** @description SHA-256 of `.noise/model/terrain.tif`, as bare lowercase hex. A receipt issued by the server: compare it as a string. */
            hash: string;
            /**
             * Format: date-time
             * @description When the terrain artifact was last written
             */
            updated_at: string;
        };
        /** @description The image a window was read from. The server stamps each entry with `transmission_basis`. */
        ProposalEvidence: {
            attribution?: string;
            captured_at?: string;
            content_sha256: string;
            /** @enum {string} */
            kind: "orthophoto" | "oblique" | "street-level" | "site-photo" | "plan" | "citygml-lod3";
            licence?: string;
            /** @description The image's opaque reference in the engagement's store, never a path. */
            source_id: string;
        };
        ProposeWindowsRequest: {
            /** @description The hash of the saved model the windows were proposed on, as the server issued it. */
            expected_hash: string;
            /** @description The per-engagement decision under which the image could be sent to the model that read it. Stamped into every evidence entry. */
            transmission_basis: string;
            windows: components["schemas"]["WindowProposal"][];
        };
        ProposeWindowsResponse: {
            /** @description The receipt of the model now saved. */
            hash: string;
            warnings: components["schemas"]["ValidationIssue"][];
            window_ids: string[];
        };
        Rectification: {
            /** @description Row-major 3×3 homography from (u, z) on the facade back to a pixel. */
            inverse: number[];
            /** @description Row-major 3×3 homography from a pixel to (u, z) on the facade, scaled so that w is positive over the photographed facade. */
            matrix: number[];
        };
        ReviewSourcesRequest: {
            /**
             * @description `--allow-unconfirmed`: answer a normative run over proposed sources rather than refuse it.
             * @default false
             */
            allow_unconfirmed?: boolean;
            /** @description The CRS the model's coordinates are in. Only the sources' properties are read. */
            crs: string;
            /** @description A GeoJSON FeatureCollection in the v1 model schema; only its `kind: source` features are reviewed. */
            model: Record<string, never>;
            /** @description The run's parameters, read as `aconiq run` reads them: trimmed, an empty or unset one as its default, an invalid one refused. Only those that decide which sources the run leaves out change the answer — `schall03_engine` — and one the standard does not know is set aside. */
            params?: {
                [key: string]: string;
            };
            /** @description The standard the run computes, as `GET /api/v1/standards` lists it. */
            standard_id: string;
        };
        ReviewSourcesResponse: {
            /** @description The `rejected` sources the run leaves out, in model order. */
            excluded_ids: string[];
            /** @description The sources the run leaves out as another standard's, apart from the rejected ones. */
            left_out_ids: string[];
            /** @description The `proposed` sources among `left_out_ids`: the run neither computes nor gates them, and records them nowhere, but the model still holds them. */
            left_out_proposed_count: number;
            /** @description The `source_*_count` and `allow_unconfirmed` keys the run records. */
            metadata: {
                [key: string]: string;
            };
            /** @description The `proposed` sources the run computes; one it leaves out is not counted. */
            proposed_count: number;
            /** @description How many sources are `rejected`: the length of `excluded_ids`. */
            rejected_count: number;
        };
        /** @description What a run will cost in time. The same JSON `aconiq run --estimate --json` prints under `estimate` and the WASM kernel's `estimate` answers with. */
        RunEstimate: {
            /** @description Variants of the run costed by their own probe — today the distance-scaled Teilstücke of a fixed-mode RLS-19 run */
            alternatives?: {
                cpu_s?: components["schemas"]["EstimateBand"];
                /** @description False when the budget ran out before the variant was probed; `units`, `cpu_s`, `wall_s` and `prepare_s` are then absent */
                measured: boolean;
                params: {
                    [key: string]: string;
                };
                /** @description Scene preparation a run in the variant would spend, included in `wall_s` — the variant's own, which differs from `probe.prepare_s` where the variant prepares part of the scene differently */
                prepare_s?: number;
                /** @description Work units of the variant */
                units?: number;
                wall_s?: components["schemas"]["EstimateBand"];
            }[];
            /** @description False for a standard without a probe; only `reason` and `standard_id` are then present. */
            available: boolean;
            /** @description `cpu_s` over the receiver count */
            cpu_per_receiver_s?: components["schemas"]["EstimateBand"];
            /** @description Compute summed over all workers, at single-worker speed */
            cpu_s?: components["schemas"]["EstimateBand"];
            inputs?: {
                /** @description The standard's own inputs by name, e.g. `buildings`, `reflector_walls`, `teilstuecke` */
                counts?: {
                    [key: string]: number;
                };
                /** @description Receivers the run computes */
                receivers: number;
                /** @description Work units over all receivers — for `rls19-road`, (source, Teilstück) pairs in the run's own segment_length_mode, plus Parkplätze; for `iso9613`, source→receiver paths; for `schall03`, one line-source walk per (speed-zone part, operation, period) on the normative chain, one source on the preview chain */
                units: number;
                /** @description Workers the estimate assumes */
                workers: number;
            };
            /** @description The speed-up over one worker the point estimate assumes, after the chunk schedule */
            parallelism?: number;
            probe?: {
                budget_exhausted: boolean;
                /** @description The probe's wall-clock budget */
                budget_s: number;
                /**
                 * @description What the units were timed on: the probing thread's CPU time where the platform has a per-thread CPU clock, so that other load on the machine during the probe is not extrapolated over the run; the wall clock otherwise (browser mode)
                 * @enum {string}
                 */
                clock: "thread_cpu" | "wall";
                /** @description What the probe took */
                elapsed_s: number;
                /** @description Probe receivers the budget reached */
                measured_receivers: number;
                /** @description Scene preparation, measured */
                prepare_s: number;
                /** @description Receivers chosen for the probe */
                probe_receivers: number;
                /** @description Work units the probe ran */
                units_timed: number;
            };
            /** @description Why there is no estimate */
            reason?: string;
            standard_id?: string;
            /** @description Elapsed time on the stated workers, scene preparation included */
            wall_s?: components["schemas"]["EstimateBand"];
        };
        RunLog: {
            lines: string[];
            run_id: string;
        };
        /** @description How far a run's compute has got, as the process computing it last reported — at most once a second, and always at the first and the last receiver. Present only while the run is `pending` or `running` and its standard reports progress (every standard but `dummy-freefield`; `beb-exposure` counts the facade receivers it computes levels for). Absent means not known, never nothing done. */
        RunProgress: {
            /** @description Receivers computed so far */
            done: number;
            /** @description Seconds left at the rate so far: elapsed / done * (total - done). Absent until a receiver has completed. A straight-line estimate, so it is only as good as receivers are alike in cost. */
            eta_seconds?: number;
            /**
             * Format: date-time
             * @description When the receiver walk began, after the model was loaded and the scene prepared
             */
            started_at: string;
            /** @description Receivers the run computes in total */
            total: number;
            /**
             * Format: date-time
             * @description When this report was written
             */
            updated_at: string;
        };
        RunProvenance: {
            /** Format: date-time */
            generated_at: string;
            /** @description Project-relative input path to its SHA-256, as bare lowercase hex. */
            input_hashes: {
                [key: string]: string;
            };
            /** @description Module metadata, including `evidence_tier`, `project_crs` and `compute_crs`. */
            metadata?: {
                [key: string]: string;
            };
            parameters?: {
                [key: string]: string;
            };
            receiver_mode?: string;
            receiver_set_id?: string;
            run_id: string;
            scenario_id: string;
            standard: {
                /**
                 * @description Which assessment question the standard answers: `planning` for an individual project's approval case, `mapping` for area-wide strategic noise mapping. The two are not interchangeable, so a result carries the context it was produced under.
                 * @enum {string}
                 */
                context?: "planning" | "mapping";
                id: string;
                profile?: string;
                version: string;
            };
            standard_data?: {
                algorithm: string;
                digest: string;
                evidence_tier: string;
                tables?: {
                    digest: string;
                    name: string;
                }[];
            };
            /** @description RFC 3339 build date, or `unknown` */
            tool_build_date?: string;
            /** @description Short source commit of the build, or `unknown` */
            tool_commit?: string;
            tool_name: string;
            tool_version: string;
        } & {
            [key: string]: unknown;
        };
        RunSummary: {
            artifacts: components["schemas"]["ArtifactRef"][];
            /**
             * @description Which assessment question the standard answers: `planning` for an individual project's approval case, `mapping` for area-wide strategic noise mapping. The two are not interchangeable, so a result carries the context it was produced under.
             * @enum {string}
             */
            context?: "planning" | "mapping";
            /** Format: date-time */
            finished_at: string;
            id: string;
            log_path: string;
            profile?: string;
            progress?: components["schemas"]["RunProgress"];
            receiver_mode?: string;
            receiver_set_id?: string;
            scenario_id: string;
            standard_id: string;
            /** Format: date-time */
            started_at: string;
            /** @enum {string} */
            status: "pending" | "running" | "completed" | "failed";
            version: string;
        };
        SplitRoadRequest: {
            /** @description The lanes of the backward (reversed) direction group; it becomes that half's `lane_count`. */
            backward_lanes: number;
            /** @description The projected CRS the feature's coordinates are in: the compute CRS, where a lane is metres wide. A geographic CRS is refused. The answer is in it too. */
            crs: string;
            /** @description One GeoJSON Feature in the v1 model schema: a `kind: source`, `source_type: line` LineString road with an id, 2D or 3D coordinates. */
            feature: Record<string, never>;
            /** @description The lanes of the forward (digitised) direction group; it becomes that half's `lane_count`. */
            forward_lanes: number;
            /**
             * @description The share of every `traffic_*` count the forward group carries; the backward group carries the rest.
             * @default 0.5
             */
            forward_share?: number;
        };
        SplitRoadResponse: {
            features: Record<string, never>[];
        };
        StandardDescriptor: {
            /**
             * @description Which assessment question the standard answers: `planning` for an individual project's approval case, `mapping` for area-wide strategic noise mapping. The two are not interchangeable, so a result carries the context it was produced under.
             * @enum {string}
             */
            context: "planning" | "mapping";
            default_version: string;
            description: string;
            /**
             * @description How far this module's output may be trusted. `normative` implements the named standard's tables and equations within the boundary declared under docs/conformance/; `preview` has sound logic but consumes preview-grade input levels; `scaffold` carries no normative coefficients and its levels are invented; `test-fixture` is a non-normative demonstrator. Only `normative` output is usable for assessment.
             * @enum {string}
             */
            evidence_tier: "normative" | "preview" | "scaffold" | "test-fixture";
            /** @description The rule this standard places generated facade receivers by (`receiver_mode` `facade`). `talaerm-window` places only at the model's sensitive windows. Absent for a standard that has no facade placement rule; such a standard refuses the facade mode. */
            facade_placement_rule?: string;
            id: string;
            versions: components["schemas"]["VersionInfo"][];
        };
        TerrainInfo: {
            /** @description Bounding box [min_x, min_y, max_x, max_y] */
            bounds: number[];
            /** @description Raster dimensions [width, height] */
            grid_size: number[];
            /** @description Pixel size [width, height] in CRS units */
            pixel_size: number[];
            /** @description The CRS the file names, as `EPSG:<code>`; null when it names none. */
            terrain_crs: string | null;
            /** @description Whether the file's CRS was held against the project's. False when the file names none, or when the project's CRS is no EPSG code: the terrain is stored and taken to be in the project's CRS. */
            terrain_crs_checked: boolean;
        };
        TransformRequest: {
            /** @description Flat and interleaved — x0, y0, x1, y1, … — not nested pairs. An odd number of values is refused. This carries a model, never a receiver grid: the model is projected first and the grid is then built in the compute CRS. */
            coordinates: number[];
            /** @description CRS the coordinates are in, e.g. `EPSG:4326` or `EPSG:25832`. */
            source_crs: string;
            /** @description CRS to project into. Omit it, or send `auto`, to let the server pick the ETRS89 / UTM zone the batch's centre falls in — the same choice `aconiq run` makes. An explicit value always transforms, which is what makes the inverse direction available. */
            target_crs?: string;
        };
        TransformResponse: {
            /** @description False only when nothing moved, and then `coordinates` are the input values verbatim — not a round trip that happens to land close. */
            applied: boolean;
            /** @description The projected batch, in the same flat interleaved order as the request. */
            coordinates: number[];
            /** @description The resolved source CRS */
            source_crs: string;
            /** @description The CRS the coordinates are actually in, which for an `auto` request is the resolved zone rather than the string that was asked for. */
            target_crs: string;
        };
        ValidationIssue: {
            code: string;
            /** @description The facade of the building `feature_id` names, for a finding about one facade. */
            facade?: {
                edge: number;
                part: number;
                ring: number;
            };
            /** @description The feature the finding is about; absent for model-wide findings */
            feature_id?: string;
            message: string;
            /** @description The values `message` interpolates, by name, for a client that words the finding itself; absent when there are none. Numbers are raw, with their unit in the name (`_m`). `field` is the property the finding is about, and `reason` is English text to show as it is. */
            params?: {
                [key: string]: string | number | boolean;
            };
        };
        VersionInfo: {
            default_profile: string;
            name: string;
            profiles: components["schemas"]["ProfileInfo"][];
        };
        WindowPlacement: {
            building_ref: string;
            edge: number;
            evidence?: Record<string, never>[];
            /** @description The window's feature id, without '/'. */
            id: string;
            part: number;
            /** @enum {string} */
            review_status?: "proposed" | "confirmed" | "rejected";
            ring: number;
            sensitive: boolean;
            window: components["schemas"]["FacadeWindowFrame"];
        };
        /** @description A window read off an image, written `proposed` and not `sensitive`: confirming it or marking its room schutzbedürftig is a person's act in the facade elevation. */
        WindowProposal: {
            building_ref: string;
            edge: number;
            evidence: components["schemas"]["ProposalEvidence"][];
            /** @description A new window feature id, without '/'. */
            id: string;
            part: number;
            ring: number;
            window: components["schemas"]["FacadeWindowFrame"];
        };
    };
    responses: never;
    parameters: never;
    requestBodies: never;
    headers: never;
    pathItems: never;
}
export type $defs = Record<string, never>;
export interface operations {
    getArtifactContent: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /** @description Artifact ID */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Artifact file content, typed by the artifact's format */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/geo+json": Record<string, never>;
                    "application/geopackage+sqlite3": string;
                    "application/json": Record<string, never>;
                    "application/octet-stream": string;
                    "application/pdf": string;
                    "image/tiff": string;
                    "text/csv": string;
                    "text/html": string;
                    "text/markdown": string;
                    "text/plain": string;
                };
            };
            /** @description Missing artifact ID */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Missing or invalid bearer token (`unauthorized`). Only reachable when the server was started with --api-token. */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Refused before routing: the Host header is not on the allowlist (`forbidden_host`), a state-changing request arrived without the X-Aconiq-Client header (`client_header_required`), or the project manifest named a path outside the project root (`forbidden_path`). */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Artifact not found */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Method not allowed */
            405: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Failed to read artifact file */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
        };
    };
    streamEvents: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description SSE stream */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "text/event-stream": string;
                };
            };
            /** @description Missing or invalid bearer token (`unauthorized`). Only reachable when the server was started with --api-token. */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Refused before routing: the Host header is not on the allowlist (`forbidden_host`), a state-changing request arrived without the X-Aconiq-Client header (`client_header_required`), or the project manifest named a path outside the project root (`forbidden_path`). */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Method not allowed */
            405: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
        };
    };
    facadeElevation: {
        parameters: {
            query?: never;
            header: {
                /** @description Any non-empty value. A CORS simple request cannot set a custom header, so requiring one forces a preflight, which the origin allowlist then answers or does not. The value is never read. */
                "X-Aconiq-Client": string;
            };
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["FacadeElevationRequest"];
            };
        };
        responses: {
            /** @description The building unfolded */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["FacadeElevationResponse"];
                };
            };
            /** @description Malformed body, a missing `crs`, `model` or `building`, a model that is not a valid FeatureCollection, a building that is not in the model or has no height, or a geographic site with no compute CRS (`bad_request`). */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Missing or invalid bearer token (`unauthorized`). Only reachable when the server was started with --api-token. */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Refused before routing: the Host header is not on the allowlist (`forbidden_host`), a state-changing request arrived without the X-Aconiq-Client header (`client_header_required`), or the project manifest named a path outside the project root (`forbidden_path`). */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Method not allowed */
            405: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Request body exceeds this endpoint's limit (`request_too_large`) */
            413: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Request body was not sent as the media type this endpoint parses (`unsupported_media_type`) */
            415: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Failed to encode the elevation */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
        };
    };
    rectifyFacade: {
        parameters: {
            query?: never;
            header: {
                /** @description Any non-empty value. A CORS simple request cannot set a custom header, so requiring one forces a preflight, which the origin allowlist then answers or does not. The value is never read. */
                "X-Aconiq-Client": string;
            };
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["PhotoTransform"];
            };
        };
        responses: {
            /** @description The homography and its inverse */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Rectification"];
                };
            };
            /** @description Malformed body, a point list that is not four [x, y] pairs, a point that is not finite, corners that are not a convex quadrilateral in the order given, or a mirrored photo (`bad_request`). */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Missing or invalid bearer token (`unauthorized`). Only reachable when the server was started with --api-token. */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Refused before routing: the Host header is not on the allowlist (`forbidden_host`), a state-changing request arrived without the X-Aconiq-Client header (`client_header_required`), or the project manifest named a path outside the project root (`forbidden_path`). */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Method not allowed */
            405: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Request body exceeds this endpoint's limit (`request_too_large`) */
            413: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Request body was not sent as the media type this endpoint parses (`unsupported_media_type`) */
            415: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Failed to encode the rectification */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
        };
    };
    placeFacadeWindow: {
        parameters: {
            query?: never;
            header: {
                /** @description Any non-empty value. A CORS simple request cannot set a custom header, so requiring one forces a preflight, which the origin allowlist then answers or does not. The value is never read. */
                "X-Aconiq-Client": string;
            };
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["PlaceWindowRequest"];
            };
        };
        responses: {
            /** @description The window feature */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["PlaceWindowResponse"];
                };
            };
            /** @description Malformed body, a missing `crs` or `model`, a model that is not a valid FeatureCollection, or a window that cannot be placed: a building not in the model, an edge it does not have, a frame that is not finite and positive, or one its edge has no room for (`bad_request`). */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Missing or invalid bearer token (`unauthorized`). Only reachable when the server was started with --api-token. */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Refused before routing: the Host header is not on the allowlist (`forbidden_host`), a state-changing request arrived without the X-Aconiq-Client header (`client_header_required`), or the project manifest named a path outside the project root (`forbidden_path`). */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Method not allowed */
            405: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Request body exceeds this endpoint's limit (`request_too_large`) */
            413: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Request body was not sent as the media type this endpoint parses (`unsupported_media_type`) */
            415: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Failed to encode the window */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
        };
    };
    proposeFacadeWindows: {
        parameters: {
            query?: never;
            header: {
                /** @description Any non-empty value. A CORS simple request cannot set a custom header, so requiring one forces a preflight, which the origin allowlist then answers or does not. The value is never read. */
                "X-Aconiq-Client": string;
            };
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ProposeWindowsRequest"];
            };
        };
        responses: {
            /** @description The windows were added; the receipt of the model now saved */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ProposeWindowsResponse"];
                };
            };
            /** @description Malformed body, a missing `expected_hash` or `transmission_basis`, or a proposal that breaks a rule: not proposed, sensitive, without evidence naming the image, an id the model already holds, or a window that cannot be placed (`bad_request`). */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Missing or invalid bearer token (`unauthorized`). Only reachable when the server was started with --api-token. */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Refused before routing: the Host header is not on the allowlist (`forbidden_host`), a state-changing request arrived without the X-Aconiq-Client header (`client_header_required`), or the project manifest named a path outside the project root (`forbidden_path`). */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description The project has no model yet (`model_not_found`). */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Method not allowed */
            405: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description The saved model is not the one `expected_hash` names (`hash_mismatch`); nothing was written. */
            409: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Request body exceeds this endpoint's limit (`request_too_large`) */
            413: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Request body was not sent as the media type this endpoint parses (`unsupported_media_type`) */
            415: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Failed to read or save the model, or the stored one cannot be decoded (`model_damaged`) */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
        };
    };
    getHealth: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description API is healthy */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["HealthResponse"];
                };
            };
            /** @description Missing or invalid bearer token (`unauthorized`). Only reachable when the server was started with --api-token. */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Refused before routing: the Host header is not on the allowlist (`forbidden_host`), a state-changing request arrived without the X-Aconiq-Client header (`client_header_required`), or the project manifest named a path outside the project root (`forbidden_path`). */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Method not allowed */
            405: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
        };
    };
    importLGLN: {
        parameters: {
            query?: never;
            header: {
                /** @description Any non-empty value. A CORS simple request cannot set a custom header, so requiring one forces a preflight, which the origin allowlist then answers or does not. The value is never read. */
                "X-Aconiq-Client": string;
            };
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ImportLGLNRequest"];
            };
        };
        responses: {
            /** @description LGLN buildings as a GeoJSON feature collection */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ImportLGLNResponse"];
                };
            };
            /** @description Invalid bounding box, a box outside Lower Saxony, or more tiles than one request may download (`lgln_too_many_tiles`) */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Missing or invalid bearer token (`unauthorized`). Only reachable when the server was started with --api-token. */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Refused before routing: the Host header is not on the allowlist (`forbidden_host`), a state-changing request arrived without the X-Aconiq-Client header (`client_header_required`), or the project manifest named a path outside the project root (`forbidden_path`). */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Method not allowed */
            405: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Request body exceeds this endpoint's limit (`request_too_large`) */
            413: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Request body was not sent as the media type this endpoint parses (`unsupported_media_type`) */
            415: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description The LGLN service could not be used (`lgln_unavailable`) */
            502: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
        };
    };
    importOSM: {
        parameters: {
            query?: never;
            header: {
                /** @description Any non-empty value. A CORS simple request cannot set a custom header, so requiring one forces a preflight, which the origin allowlist then answers or does not. The value is never read. */
                "X-Aconiq-Client": string;
            };
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ImportOSMRequest"];
            };
        };
        responses: {
            /** @description Imported GeoJSON feature collection */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": Record<string, never>;
                };
            };
            /** @description Invalid OSM import request */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Missing or invalid bearer token (`unauthorized`). Only reachable when the server was started with --api-token. */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Refused before routing: the Host header is not on the allowlist (`forbidden_host`), a state-changing request arrived without the X-Aconiq-Client header (`client_header_required`), or the project manifest named a path outside the project root (`forbidden_path`). */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Method not allowed */
            405: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Request body exceeds this endpoint's limit (`request_too_large`) */
            413: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Request body was not sent as the media type this endpoint parses (`unsupported_media_type`) */
            415: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Overpass API request failed. When the server answered at all, details.upstream_status carries the status it sent. */
            502: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
        };
    };
    importTerrain: {
        parameters: {
            query?: never;
            header: {
                /** @description Any non-empty value. A CORS simple request cannot set a custom header, so requiring one forces a preflight, which the origin allowlist then answers or does not. The value is never read. */
                "X-Aconiq-Client": string;
            };
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "multipart/form-data": {
                    /** @description Replace the terrain only if the stored one still has this SHA-256 — the hash the project status reports — or, as `none`, only if there is none. A mismatch is answered with 409 `hash_mismatch` and nothing is written. Omit it to replace unconditionally. */
                    expected_hash?: string;
                    /** Format: binary */
                    file: string;
                };
            };
        };
        responses: {
            /** @description Imported terrain metadata */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["TerrainInfo"];
                };
            };
            /** @description Invalid terrain import request, or a malformed `expected_hash`. A GeoTIFF that names another CRS than the project's is refused with `terrain_crs_mismatch`, whatever `expected_hash` says: details.terrain_crs and details.project_crs name the two. Nothing is written. */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Missing or invalid bearer token (`unauthorized`). Only reachable when the server was started with --api-token. */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Refused before routing: the Host header is not on the allowlist (`forbidden_host`), a state-changing request arrived without the X-Aconiq-Client header (`client_header_required`), or the project manifest named a path outside the project root (`forbidden_path`). */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Project not initialized */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Method not allowed */
            405: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description `expected_hash` no longer names the stored terrain (`hash_mismatch`): details.current_hash is the hash there now, or `none`. Nothing is written. */
            409: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Request body exceeds this endpoint's limit (`request_too_large`) */
            413: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Request body was not sent as the media type this endpoint parses (`unsupported_media_type`) */
            415: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Failed to persist terrain artifact */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
        };
    };
    getModel: {
        parameters: {
            query?: {
                /** @description CRS to return the coordinates in, e.g. `EPSG:4326` to draw the model on a web map. Omit it to receive the model in the project CRS, unmodified. */
                crs?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The stored model */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ModelResponse"];
                };
            };
            /** @description `crs` is not a recognised CRS identifier (`bad_request`) */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Missing or invalid bearer token (`unauthorized`). Only reachable when the server was started with --api-token. */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Refused before routing: the Host header is not on the allowlist (`forbidden_host`), a state-changing request arrived without the X-Aconiq-Client header (`client_header_required`), or the project manifest named a path outside the project root (`forbidden_path`). */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description The project is not initialized (`not_found`), or it is but no model has been saved yet (`model_not_found`). The two are separate codes because a client has to be able to tell them apart. */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Method not allowed */
            405: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Failed to read the stored model, or it is there and cannot be decoded (`model_damaged`) */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
        };
    };
    saveModel: {
        parameters: {
            query?: never;
            header: {
                /** @description Any non-empty value. A CORS simple request cannot set a custom header, so requiring one forces a preflight, which the origin allowlist then answers or does not. The value is never read. */
                "X-Aconiq-Client": string;
            };
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ModelSaveRequest"];
            };
        };
        responses: {
            /** @description Model written; the paths are project-relative */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ModelSaveResponse"];
                };
            };
            /** @description Malformed body, missing `model`, or a document that is not a FeatureCollection (`bad_request`); or a model that parsed but failed schema validation (`model_invalid`, whose details.errors lists each finding as a ValidationIssue with its feature_id). Nothing is written in either case. */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Missing or invalid bearer token (`unauthorized`). Only reachable when the server was started with --api-token. */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Refused before routing: the Host header is not on the allowlist (`forbidden_host`), a state-changing request arrived without the X-Aconiq-Client header (`client_header_required`), or the project manifest named a path outside the project root (`forbidden_path`). */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Project not initialized */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Method not allowed */
            405: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description `expected_hash` no longer names the stored model (`hash_mismatch`): details.current_hash is the hash there now, or `none`. Nothing is written. */
            409: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Request body exceeds this endpoint's limit (`request_too_large`) */
            413: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Request body was not sent as the media type this endpoint parses (`unsupported_media_type`) */
            415: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Failed to persist the model */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
        };
    };
    getOpenAPI: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description This OpenAPI document */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": Record<string, never>;
                };
            };
            /** @description Missing or invalid bearer token (`unauthorized`). Only reachable when the server was started with --api-token. */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Refused before routing: the Host header is not on the allowlist (`forbidden_host`), a state-changing request arrived without the X-Aconiq-Client header (`client_header_required`), or the project manifest named a path outside the project root (`forbidden_path`). */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Method not allowed */
            405: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
        };
    };
    getProjectStatus: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Loaded project status */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ProjectStatusResponse"];
                };
            };
            /** @description Missing or invalid bearer token (`unauthorized`). Only reachable when the server was started with --api-token. */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Refused before routing: the Host header is not on the allowlist (`forbidden_host`), a state-changing request arrived without the X-Aconiq-Client header (`client_header_required`), or the project manifest named a path outside the project root (`forbidden_path`). */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Project not initialized */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Method not allowed */
            405: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Internal server error, or the project manifest cannot be decoded (`manifest_damaged`), which every route that reads the project answers */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
        };
    };
    listRuns: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Run summaries ordered newest first */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["RunSummary"][];
                };
            };
            /** @description Missing or invalid bearer token (`unauthorized`). Only reachable when the server was started with --api-token. */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Refused before routing: the Host header is not on the allowlist (`forbidden_host`), a state-changing request arrived without the X-Aconiq-Client header (`client_header_required`), or the project manifest named a path outside the project root (`forbidden_path`). */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Project not initialized */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Method not allowed */
            405: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Internal server error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
        };
    };
    createRun: {
        parameters: {
            query?: never;
            header: {
                /** @description Any non-empty value. A CORS simple request cannot set a custom header, so requiring one forces a preflight, which the origin allowlist then answers or does not. The value is never read. */
                "X-Aconiq-Client": string;
            };
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CreateRunRequest"];
            };
        };
        responses: {
            /** @description The run has started; its summary, normally with status `running` */
            202: {
                headers: {
                    /** @description The run resource to poll */
                    Location?: string;
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["RunSummary"];
                };
            };
            /** @description Invalid run request */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Missing or invalid bearer token (`unauthorized`). Only reachable when the server was started with --api-token. */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Refused before routing: the Host header is not on the allowlist (`forbidden_host`), a state-changing request arrived without the X-Aconiq-Client header (`client_header_required`), or the project manifest named a path outside the project root (`forbidden_path`). */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Project not initialized (`not_found`), or it lacks what the run computes from: a model (`model_not_found`), the file model_path names (`model_file_not_found`) or the file of its terrain (`terrain_not_found`) */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Method not allowed */
            405: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Request body exceeds this endpoint's limit (`request_too_large`) */
            413: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Request body was not sent as the media type this endpoint parses (`unsupported_media_type`) */
            415: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description The run could not be started (`run_failed`), or the project's stored model (`model_damaged`) or terrain (`terrain_damaged`) cannot be decoded */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description The server is shutting down (`server_stopping`) */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
        };
    };
    estimateRun: {
        parameters: {
            query?: never;
            header: {
                /** @description Any non-empty value. A CORS simple request cannot set a custom header, so requiring one forces a preflight, which the origin allowlist then answers or does not. The value is never read. */
                "X-Aconiq-Client": string;
            };
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CreateRunRequest"];
            };
        };
        responses: {
            /** @description The estimate */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["RunEstimate"];
                };
            };
            /** @description Invalid run request, or one the run command refuses */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Missing or invalid bearer token (`unauthorized`). Only reachable when the server was started with --api-token. */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Refused before routing: the Host header is not on the allowlist (`forbidden_host`), a state-changing request arrived without the X-Aconiq-Client header (`client_header_required`), or the project manifest named a path outside the project root (`forbidden_path`). */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Project not initialized (`not_found`), or it lacks what the run computes from: a model (`model_not_found`), the file model_path names (`model_file_not_found`) or the file of its terrain (`terrain_not_found`) */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Method not allowed */
            405: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description A newer estimate replaced this one before it finished (`estimate_superseded`) */
            409: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Request body exceeds this endpoint's limit (`request_too_large`) */
            413: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Request body was not sent as the media type this endpoint parses (`unsupported_media_type`) */
            415: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description The estimate could not be taken (`run_failed`), or the project's stored model (`model_damaged`) or terrain (`terrain_damaged`) cannot be decoded */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
        };
    };
    getRun: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /** @description Run ID */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The run's summary */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["RunSummary"];
                };
            };
            /** @description Missing or invalid bearer token (`unauthorized`). Only reachable when the server was started with --api-token. */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Refused before routing: the Host header is not on the allowlist (`forbidden_host`), a state-changing request arrived without the X-Aconiq-Client header (`client_header_required`), or the project manifest named a path outside the project root (`forbidden_path`). */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Project not initialized, or no run with this ID (`not_found`) */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Method not allowed */
            405: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Internal server error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
        };
    };
    deleteRun: {
        parameters: {
            query?: never;
            header: {
                /** @description Any non-empty value. A CORS simple request cannot set a custom header, so requiring one forces a preflight, which the origin allowlist then answers or does not. The value is never read. */
                "X-Aconiq-Client": string;
            };
            path: {
                /** @description Run ID */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The run was deleted; the body says what was removed and what was kept */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["DeleteRunResponse"];
                };
            };
            /** @description Missing or malformed run ID */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Missing or invalid bearer token (`unauthorized`). Only reachable when the server was started with --api-token. */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Refused before routing: the Host header is not on the allowlist (`forbidden_host`), a state-changing request arrived without the X-Aconiq-Client header (`client_header_required`), or the project manifest named a path outside the project root (`forbidden_path`). */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Project not initialized, or no run with this ID (`not_found`) */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Method not allowed */
            405: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description The run is still pending or running (`run_not_finished`), or it holds export bundles inside its own directory (`export_inside_run`). Nothing was removed. */
            409: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Request body exceeds this endpoint's limit (`request_too_large`) */
            413: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Failed to update the manifest or remove the run directory */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
        };
    };
    cancelRun: {
        parameters: {
            query?: never;
            header: {
                /** @description Any non-empty value. A CORS simple request cannot set a custom header, so requiring one forces a preflight, which the origin allowlist then answers or does not. The value is never read. */
                "X-Aconiq-Client": string;
            };
            path: {
                /** @description Run ID */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The run has been told to stop; its summary as it stands */
            202: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["RunSummary"];
                };
            };
            /** @description Missing or invalid bearer token (`unauthorized`). Only reachable when the server was started with --api-token. */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Refused before routing: the Host header is not on the allowlist (`forbidden_host`), a state-changing request arrived without the X-Aconiq-Client header (`client_header_required`), or the project manifest named a path outside the project root (`forbidden_path`). */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Project not initialized, or no run with this ID (`not_found`) */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Method not allowed */
            405: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description The run has already finished (`run_not_running`), or it is running in a process this server did not start (`run_not_owned`) */
            409: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Request body exceeds this endpoint's limit (`request_too_large`) */
            413: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description The project manifest could not be read; nothing was signalled */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
        };
    };
    getRunContours: {
        parameters: {
            query?: {
                /** @description dB step between contour levels. Must be positive and give at most 1000 levels per band; omitted it defaults to the EU END convention. */
                interval?: number;
                /** @description CRS to return the contours in, as an EPSG identifier. Defaults to `EPSG:4326`. The response always names the CRS it is actually in. */
                crs?: string;
            };
            header?: never;
            path: {
                /** @description Run ID */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Contour lines, with the CRS and the dB interval they were generated at */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ContourResult"];
                };
            };
            /** @description Missing run ID, a non-positive or unparseable `interval`, one so small that a band would be traced at more than 1000 levels, or a `crs` that is not a recognised identifier (`bad_request`); or a CRS at either end carries no EPSG code, so the contours cannot be moved into it (`crs_not_projectable`, the same code POST /api/v1/transform answers with for the same cause). A different `crs` on the same run answers. */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Missing or invalid bearer token (`unauthorized`). Only reachable when the server was started with --api-token. */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Refused before routing: the Host header is not on the allowlist (`forbidden_host`), a state-changing request arrived without the X-Aconiq-Client header (`client_header_required`), or the project manifest named a path outside the project root (`forbidden_path`). */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Project not initialized, or no run with this ID (`not_found`); or the run exists but recorded no result raster (`run_has_no_raster`), which is what a receiver mode other than an auto grid produces. */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Method not allowed */
            405: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description The run's raster declares no georeference (`run_has_no_grid`): it was computed over receivers placed individually, which record no cell size, so no `interval` and no `crs` would make this call succeed. The message is the contour package's own, worded as `aconiq export` words it. */
            409: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Failed to read the run's raster files */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
        };
    };
    getRunLog: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /** @description Run ID */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Log lines for the requested run */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["RunLog"];
                };
            };
            /** @description Missing run ID */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Missing or invalid bearer token (`unauthorized`). Only reachable when the server was started with --api-token. */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Refused before routing: the Host header is not on the allowlist (`forbidden_host`), a state-changing request arrived without the X-Aconiq-Client header (`client_header_required`), or the project manifest named a path outside the project root (`forbidden_path`). */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Run not found */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Method not allowed */
            405: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Failed to read log */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
        };
    };
    getRunProvenance: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /** @description Run ID */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The run's provenance manifest */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["RunProvenance"];
                };
            };
            /** @description Missing or invalid bearer token (`unauthorized`). Only reachable when the server was started with --api-token. */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Refused before routing: the Host header is not on the allowlist (`forbidden_host`), a state-changing request arrived without the X-Aconiq-Client header (`client_header_required`), or the project manifest named a path outside the project root (`forbidden_path`). */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Project not initialized, run not found, or its provenance.json is missing */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Method not allowed */
            405: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Failed to read the provenance file */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
        };
    };
    reviewSources: {
        parameters: {
            query?: never;
            header: {
                /** @description Any non-empty value. A CORS simple request cannot set a custom header, so requiring one forces a preflight, which the origin allowlist then answers or does not. The value is never read. */
                "X-Aconiq-Client": string;
            };
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ReviewSourcesRequest"];
            };
        };
        responses: {
            /** @description Which sources the run leaves out, and how many proposed ones it computes */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ReviewSourcesResponse"];
                };
            };
            /** @description Malformed body, a missing `crs` or `model`, a model that does not normalize, a source whose `review_status` or evidence the run refuses, an unknown standard, a source the run refuses (marked as both road and rail), or a normative run over proposed sources without `allow_unconfirmed` (`bad_request`). The message is the run's. */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Missing or invalid bearer token (`unauthorized`). Only reachable when the server was started with --api-token. */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Refused before routing: the Host header is not on the allowlist (`forbidden_host`), a state-changing request arrived without the X-Aconiq-Client header (`client_header_required`), or the project manifest named a path outside the project root (`forbidden_path`). */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Method not allowed */
            405: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Request body exceeds this endpoint's limit (`request_too_large`) */
            413: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Request body was not sent as the media type this endpoint parses (`unsupported_media_type`) */
            415: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description The server has no standards registry (`standards_unavailable`) */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
        };
    };
    splitRoad: {
        parameters: {
            query?: never;
            header: {
                /** @description Any non-empty value. A CORS simple request cannot set a custom header, so requiring one forces a preflight, which the origin allowlist then answers or does not. The value is never read. */
                "X-Aconiq-Client": string;
            };
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["SplitRoadRequest"];
            };
        };
        responses: {
            /** @description The two direction groups, forward first */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["SplitRoadResponse"];
                };
            };
            /** @description Malformed body, a missing `crs` or `feature`, a geographic `crs`, a feature that is not a LineString line source with an id, one that already carries `rls19_directional_sources`, a lane count below 1, a `forward_share` outside (0, 1), a road with fewer than two distinct vertices, or a `traffic_*` property that is not a number (`bad_request`). */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Missing or invalid bearer token (`unauthorized`). Only reachable when the server was started with --api-token. */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Refused before routing: the Host header is not on the allowlist (`forbidden_host`), a state-changing request arrived without the X-Aconiq-Client header (`client_header_required`), or the project manifest named a path outside the project root (`forbidden_path`). */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Method not allowed */
            405: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Request body exceeds this endpoint's limit (`request_too_large`) */
            413: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Request body was not sent as the media type this endpoint parses (`unsupported_media_type`) */
            415: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Failed to encode the split */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
        };
    };
    listStandards: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description List of registered noise standards with their versions and profiles */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["StandardDescriptor"][];
                };
            };
            /** @description Missing or invalid bearer token (`unauthorized`). Only reachable when the server was started with --api-token. */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Refused before routing: the Host header is not on the allowlist (`forbidden_host`), a state-changing request arrived without the X-Aconiq-Client header (`client_header_required`), or the project manifest named a path outside the project root (`forbidden_path`). */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Method not allowed */
            405: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Standards registry not configured */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
        };
    };
    transformCoordinates: {
        parameters: {
            query?: never;
            header: {
                /** @description Any non-empty value. A CORS simple request cannot set a custom header, so requiring one forces a preflight, which the origin allowlist then answers or does not. The value is never read. */
                "X-Aconiq-Client": string;
            };
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["TransformRequest"];
            };
        };
        responses: {
            /** @description Projected batch; `target_crs` names the CRS the coordinates are actually in */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["TransformResponse"];
                };
            };
            /** @description Malformed body, an odd number of coordinate values, or a CRS that could not be parsed (`bad_request`); or a CRS pair that cannot be projected at all — a geographic site outside ETRS89 / UTM zones 31 to 34, or a pair with no route between them (`crs_not_projectable`, whose details.reason separates the two). The message is the projector's own, worded exactly as `aconiq run` words it. */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Missing or invalid bearer token (`unauthorized`). Only reachable when the server was started with --api-token. */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Refused before routing: the Host header is not on the allowlist (`forbidden_host`), a state-changing request arrived without the X-Aconiq-Client header (`client_header_required`), or the project manifest named a path outside the project root (`forbidden_path`). */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Method not allowed */
            405: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Request body exceeds this endpoint's limit (`request_too_large`) */
            413: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Request body was not sent as the media type this endpoint parses (`unsupported_media_type`) */
            415: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
            /** @description Failed to encode the projected batch */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ErrorEnvelope"];
                };
            };
        };
    };
}
