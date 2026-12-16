export interface ImageTransformOptions {
  width?: number;
  height?: number;
  fit?: "scale-down" | "cover";
}

export interface ImagePreset {
  transform: ImageTransformOptions;

  animated?: true;

  quality: number;
}

export const PRESETS = {
  avatar: {
    transform: { width: 160, height: 160, fit: "cover" },
    quality: 60,
  },
  thumb: {
    transform: { width: 240, height: 240, fit: "cover" },
    quality: 70,
  },
  card: {
    transform: { width: 720, height: 540, fit: "cover" },
    quality: 75,
  },
  detail: {
    transform: { width: 1280, fit: "scale-down" },
    quality: 80,
  },
  banner: {
    transform: { width: 1600, fit: "scale-down" },
    quality: 85,
  },
  chat: {
    transform: { width: 720, fit: "scale-down" },
    quality: 75,
  },

  motion: {
    transform: { width: 720, fit: "scale-down" },
    quality: 70,
    animated: true,
  },
} as const satisfies Record<string, ImagePreset>;

export type TransformPresetName = keyof typeof PRESETS;
export const ORIGINAL_PRESET_NAME = "original" as const;

export type PresetName = TransformPresetName | typeof ORIGINAL_PRESET_NAME;

export function isKnownPreset(preset: string): preset is PresetName {
  return preset === ORIGINAL_PRESET_NAME || Object.prototype.hasOwnProperty.call(PRESETS, preset);
}

export function isTransformPreset(preset: string): preset is TransformPresetName {
  return Object.prototype.hasOwnProperty.call(PRESETS, preset);
}

export function isAnimatedPreset(preset: TransformPresetName): boolean {
  return (PRESETS[preset] as ImagePreset).animated === true;
}
