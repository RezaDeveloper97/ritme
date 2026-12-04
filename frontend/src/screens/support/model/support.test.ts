import { describe, expect, it } from 'vitest';

import { boxesSchema, contactOf, isReportValid, sniffImage } from './support';

const boxes = boxesSchema.parse({
  sections: [
    { id: 1, heading: 'پیش‌بینی پریودم دقیق نیست', body: 'سیکل بیشتری ثبت کن', link_label: null, link_url: null },
    { id: 2, heading: 'تلفن پشتیبانی', body: 'شنبه تا چهارشنبه', link_label: '021 0000', link_url: 'tel:0210000' },
    { id: 3, heading: 'ایمیل', body: 'پاسخ سریع', link_label: 'a@b.c', link_url: 'mailto:a@b.c' },
    { id: 4, heading: 'بد', body: 'x', link_label: 'x', link_url: 'javascript:alert(1)' },
  ],
});

describe('support model', () => {
  it('reads the phone and the chat target by link scheme, ignoring unsafe links', () => {
    const c = contactOf(boxes);
    expect(c.phone?.id).toBe(2);
    expect(c.chat?.id).toBe(3);
    expect(boxes[3]?.linkUrl).toBeNull();
  });

  it('accepts only JPEG, PNG and WebP judged by their bytes', () => {
    const bytes = (...b: number[]) => new Uint8Array(b);
    expect(sniffImage(bytes(0xff, 0xd8, 0xff, 0xe0))).toBe('jpeg');
    expect(sniffImage(bytes(0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a))).toBe('png');
    expect(sniffImage(new TextEncoder().encode('RIFF\0\0\0\0WEBPVP8 '))).toBe('webp');
    expect(sniffImage(new TextEncoder().encode('<svg onload="alert(1)">'))).toBeNull();
    expect(sniffImage(new TextEncoder().encode('<html><script>'))).toBeNull();
    expect(sniffImage(new TextEncoder().encode('GIF89a'))).toBeNull();
    expect(sniffImage(bytes())).toBeNull();
  });

  it('validates the report length', () => {
    expect(isReportValid('short')).toBe(false);
    expect(isReportValid('long enough text')).toBe(true);
  });
});
