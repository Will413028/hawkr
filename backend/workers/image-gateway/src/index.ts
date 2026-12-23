import {
  ORIGINAL_PRESET_NAME,
  PRESETS,
  isAnimatedPreset,
  isKnownPreset,
  isTransformPreset,
  type PresetName,
  type TransformPresetName,
} from "./presets";

export interface Env {
  MEDIA_BUCKET: R2Bucket;
  IMAGES: ImagesBinding;
}

const PUBLIC_KEY_PREFIX = "public/";

const IMMUTABLE_CACHE_CONTROL = "public, max-age=31536000, immutable";
const FALLBACK_CACHE_CONTROL = "public, max-age=60";

const CORS_ALLOW_ORIGIN = "*";
const PREFLIGHT_MAX_AGE = "86400";

const ROUTE_PATTERN = /^\/i\/([^/]+)\/(.+)$/;

type NegotiatedFormat = "image/avif" | "image/webp" | "image/jpeg" | "image/gif";

export default {
  async fetch(request: Request, env: Env, ctx: ExecutionContext): Promise<Response> {
    if (request.method === "OPTIONS") {
      return preflightResponse();
    }

    if (request.method !== "GET" && request.method !== "HEAD") {
      return errorResponse("Not Found", 404);
    }

    const url = new URL(request.url);
    const match = ROUTE_PATTERN.exec(url.pathname);
    if (!match) {
      return errorResponse("Not Found", 404);
    }
    const [, presetParam, objectKey] = match;

    if (!isKnownPreset(presetParam)) {
      return errorResponse("Unknown preset", 400);
    }
    const preset = presetParam;

    if (!objectKey.startsWith(PUBLIC_KEY_PREFIX)) {
      return errorResponse("Not Found", 404);
    }

    const format = isTransformPreset(preset)
    ? negotiateFormat(request.headers.get("Accept"), isAnimatedPreset(preset))
    : null;
    const cache = caches.default;
    const cacheKey = new Request(buildCacheKeyUrl(url, format), { method: "GET", headers: request.headers });

    const cached = await cache.match(cacheKey);
    if (cached) {
      return finalizeResponse(cached, request.method);
    }

    const response = await buildResponse(env, objectKey, preset, format);
    if (response.status === 200) {
      ctx.waitUntil(cache.put(cacheKey, response.clone()));
    }
    return finalizeResponse(response, request.method);
  },
} satisfies ExportedHandler<Env>;

async function buildResponse(
  env: Env,
  objectKey: string,
  preset: PresetName,
  format: NegotiatedFormat | null,
): Promise<Response> {
  const object = await env.MEDIA_BUCKET.get(objectKey);
  if (object === null) {
    return new Response("Not Found", { status: 404 });
  }

  const contentType = object.httpMetadata?.contentType ?? "application/octet-stream";
  const contentDisposition = object.httpMetadata?.contentDisposition;
  const bytes = await object.arrayBuffer();

  if (preset === ORIGINAL_PRESET_NAME || !contentType.startsWith("image/") || format === null) {
    return originalResponse(bytes, contentType, contentDisposition, IMMUTABLE_CACHE_CONTROL);
  }

  try {
    return await transformedResponse(env, bytes, preset, format);
  } catch (err) {
    console.error(`ImageGateway.transform.fallback preset=${preset} key=${objectKey}`, err);
    return originalResponse(bytes, contentType, contentDisposition, FALLBACK_CACHE_CONTROL);
  }
}

function originalResponse(
  bytes: ArrayBuffer,
  contentType: string,
  contentDisposition: string | undefined,
  cacheControl: string,
): Response {
  const headers = new Headers();
  headers.set("Content-Type", contentType);
  headers.set("Cache-Control", cacheControl);
  if (contentDisposition) {
    headers.set("Content-Disposition", contentDisposition);
  }
  return new Response(bytes, { status: 200, headers });
}

async function transformedResponse(
  env: Env,
  bytes: ArrayBuffer,
  preset: TransformPresetName,
  format: NegotiatedFormat,
): Promise<Response> {
  const config = PRESETS[preset];
  const result = await env.IMAGES.input(new Response(bytes.slice(0)).body!)
    .transform(config.transform)
    .output(outputOptionsFor(preset, format));

  const raw = result.response();
  const outputBytes = await raw.arrayBuffer();
  if (outputBytes.byteLength === 0) {
    throw new Error("Images binding produced empty output (source likely undecodable)");
  }

  const headers = new Headers(raw.headers);
  headers.set("Cache-Control", IMMUTABLE_CACHE_CONTROL);
  return new Response(outputBytes, { status: raw.status, headers });
}

export function outputOptionsFor(
  preset: TransformPresetName,
  format: NegotiatedFormat,
): { format: NegotiatedFormat; quality: number; anim?: boolean } {
  const config = PRESETS[preset];
  return isAnimatedPreset(preset)
    ? { format, quality: config.quality, anim: true }
    : { format, quality: config.quality };
}

export function negotiateFormat(acceptHeader: string | null, animated = false): NegotiatedFormat {
  const accept = acceptHeader ?? "";
  if (animated) {
    return accept.includes("image/webp") ? "image/webp" : "image/gif";
  }
  if (accept.includes("image/avif")) {
    return "image/avif";
  }
  if (accept.includes("image/webp")) {
    return "image/webp";
  }
  return "image/jpeg";
}

function buildCacheKeyUrl(url: URL, format: NegotiatedFormat | null): string {
  if (format === null) {
    return url.toString();
  }
  const keyUrl = new URL(url.toString());
  keyUrl.searchParams.set("__fmt", format);
  return keyUrl.toString();
}

function finalizeResponse(response: Response, method: string): Response {
  const headers = new Headers(response.headers);
  headers.set("Access-Control-Allow-Origin", CORS_ALLOW_ORIGIN);
  const body = method === "HEAD" ? null : response.body;
  return new Response(body, { status: response.status, statusText: response.statusText, headers });
}

function errorResponse(message: string, status: number): Response {
  const headers = new Headers();
  headers.set("Access-Control-Allow-Origin", CORS_ALLOW_ORIGIN);
  return new Response(message, { status, headers });
}

function preflightResponse(): Response {
  const headers = new Headers();
  headers.set("Access-Control-Allow-Origin", CORS_ALLOW_ORIGIN);
  headers.set("Access-Control-Allow-Methods", "GET, HEAD");
  headers.set("Access-Control-Allow-Headers", "*");
  headers.set("Access-Control-Max-Age", PREFLIGHT_MAX_AGE);
  return new Response(null, { status: 204, headers });
}
