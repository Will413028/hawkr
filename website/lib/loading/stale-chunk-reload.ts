export const STALE_CHUNK_RELOAD_MARKER_KEY = "__hk_stale_chunk_reload_at";
export const STALE_CHUNK_RELOAD_CLASS = "hk-stale-chunk-reload";
export const STALE_CHUNK_RELOAD_PENDING_CLASS = "hk-stale-chunk-reload-pending";

const STALE_CHUNK_RELOAD_MARKER_TTL_MS = 60_000;

export const STALE_CHUNK_RELOAD_BOOT_SCRIPT = `!function(){try{var k=${JSON.stringify(
	STALE_CHUNK_RELOAD_MARKER_KEY,
)},v=Number(window.sessionStorage.getItem(k)||"0");window.sessionStorage.removeItem(k);if(v&&Date.now()-v<${STALE_CHUNK_RELOAD_MARKER_TTL_MS}){document.documentElement.classList.add(${JSON.stringify(
	STALE_CHUNK_RELOAD_CLASS,
)},${JSON.stringify(STALE_CHUNK_RELOAD_PENDING_CLASS)})}}catch(e){}}();`;
