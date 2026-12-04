/**
 * The assistant clinic's characters (goose 00150): every department is a named character — «نیلا» (women's and
 * general health), «رها» (sexual health), «یاس» (skin & beauty), «پونه» (nutrition), «آرام» (mental health). Her name,
 * role (tagline) and greeting (intro) are admin data; her portrait is a static asset keyed by the department code
 * (made in Canva, `public/assistant/avatars/<code>.webp`). A department without one falls back to its icon.
 */
const WITH_AVATAR = new Set(['gynecology', 'sexual_health', 'skin_beauty', 'nutrition', 'mental_health']);

export const deptAvatar = (code: string): string | null => (WITH_AVATAR.has(code) ? `/assistant/avatars/${code}.webp` : null);
