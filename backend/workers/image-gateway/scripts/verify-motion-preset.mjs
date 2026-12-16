
const [, , baseUrl, objectKey] = process.argv;
if (!baseUrl || !objectKey) {
  console.error("用法：node scripts/verify-motion-preset.mjs <mediaBaseUrl> <objectKey>");
  process.exit(2);
}

function inspectGif(bytes) {
  if (bytes.length < 13) return null;
  let p = 10;
  const packed = bytes[p];
  p = 13;
  if (packed & 0x80) {
    p += 3 * (1 << ((packed & 0x07) + 1));
  }
  const skipSubBlocks = () => {
    while (p < bytes.length) {
      const size = bytes[p++];
      if (size === 0) return;
      p += size;
    }
  };
  let frames = 0;
  while (p < bytes.length) {
    const marker = bytes[p++];
    if (marker === 0x3b) break;
    if (marker === 0x21) {
      p++;
      skipSubBlocks();
      continue;
    }
    if (marker === 0x2c) {
      frames++;
      p += 8;
      const local = bytes[p++];
      if (local & 0x80) p += 3 * (1 << ((local & 0x07) + 1));
      p++;
      skipSubBlocks();
      continue;
    }
    return { frames, truncated: true };
  }
  return { frames, truncated: false };
}

function inspectWebp(bytes) {
  let p = 12;
  let anmf = 0;
  const fourCC = (at) => String.fromCharCode(bytes[at], bytes[at + 1], bytes[at + 2], bytes[at + 3]);
  while (p + 8 <= bytes.length) {
    const cc = fourCC(p);
    const size = bytes[p + 4] | (bytes[p + 5] << 8) | (bytes[p + 6] << 16) | (bytes[p + 7] << 24);
    if (cc === "ANMF") anmf++;
    p += 8 + size + (size % 2);
  }
  return { frames: anmf };
}

function looksAnimated(buffer) {
  const bytes = new Uint8Array(buffer);
  const head = Buffer.from(bytes.subarray(0, 12)).toString("latin1");
  if (head.startsWith("RIFF") && head.includes("WEBP")) {
    const { frames } = inspectWebp(bytes);
    return { animated: frames > 1, container: `webp(${frames} frames)` };
  }
  if (head.startsWith("GIF8")) {
    const info = inspectGif(bytes);
    if (info === null) return { animated: false, container: "gif(unparseable)" };
    return {
      animated: info.frames > 1 && !info.truncated,
      container: `gif(${info.frames} frames${info.truncated ? ", truncated" : ""})`,
    };
  }
  return { animated: false, container: `unknown(${head.slice(0, 4)})` };
}

async function probe(preset, accept) {
  const url = `${baseUrl.replace(/\/$/, "")}/i/${preset}/${objectKey}`;
  const started = Date.now();
  const res = await fetch(url, { headers: accept ? { Accept: accept } : {} });
  const body = await res.arrayBuffer();
  return {
    preset,
    accept: accept ?? "(none)",
    status: res.status,
    contentType: res.headers.get("content-type"),
    bytes: body.byteLength,
    ms: Date.now() - started,
    ...looksAnimated(body),
  };
}

const rows = [
  await probe("original", null),
  await probe("motion", "image/avif,image/webp,*/*"),
  await probe("motion", null),
];

for (const r of rows) {
  console.log(
    `${r.preset.padEnd(9)} accept=${r.accept.padEnd(26)} ${r.status} ${String(r.contentType).padEnd(11)} ` +
      `${String(r.bytes).padStart(9)} B  ${String(r.ms).padStart(5)} ms  animated=${r.animated}  ${r.container}`,
  );
}

const original = rows[0];
const motionWebp = rows[1];
const motionPlain = rows[2];

const failures = [];
if (original.status !== 200) failures.push(`原檔取不到（${original.status}），這顆 key 不能用來驗`);
if (!original.animated) failures.push("原檔本身就不是動圖，換一顆真的 GIF 再驗");
for (const r of [motionWebp, motionPlain]) {
  if (r.status !== 200) failures.push(`motion accept=${r.accept} 回 ${r.status}`);
  if (!r.animated) failures.push(`motion accept=${r.accept} 輸出不是動的（${r.container}）`);
  if (r.bytes === original.bytes) {
    failures.push(`motion accept=${r.accept} 與原檔位元組數相同，等於 degrade 直出、轉換沒生效`);
  }
  if (r.bytes >= original.bytes) {
    failures.push(`motion accept=${r.accept} 沒有變小（${r.bytes} >= ${original.bytes}）`);
  }
}

if (failures.length > 0) {
  console.error("\n❌ 驗證失敗：");
  for (const f of failures) console.error(`  - ${f}`);
  process.exit(1);
}

const saved = (1 - motionWebp.bytes / original.bytes) * 100;
console.log(`\n✅ motion 生效：動畫保留，webp 版省下 ${saved.toFixed(1)}%（${original.bytes} → ${motionWebp.bytes} B）`);
