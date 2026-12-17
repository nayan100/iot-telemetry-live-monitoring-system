import { describe, expect, it } from 'vitest';
import { DEFAULT_MAP_TILE_URL, resolveMapTileUrl } from './mapConfig';

describe('resolveMapTileUrl', () => {
  it('returns default CARTO dark tile URL when no overrides or key exist', () => {
    expect(resolveMapTileUrl(undefined, '')).toBe(DEFAULT_MAP_TILE_URL);
  });

  it('appends key query parameter when CARTO_API_KEY is provided', () => {
    expect(resolveMapTileUrl(DEFAULT_MAP_TILE_URL, 'my-secret-key')).toBe(
      `${DEFAULT_MAP_TILE_URL}?key=my-secret-key`
    );
  });

  it('uses & when URL already has query parameters', () => {
    expect(resolveMapTileUrl('https://tiles.example.com/{z}/{x}/{y}.png?style=dark', 'k123')).toBe(
      'https://tiles.example.com/{z}/{x}/{y}.png?style=dark&key=k123'
    );
  });

  it('replaces {apiKey} placeholder when present in template URL', () => {
    expect(
      resolveMapTileUrl('https://api.maptiler.com/maps/dark/{z}/{x}/{y}.png?key={apiKey}', 'abc')
    ).toBe('https://api.maptiler.com/maps/dark/{z}/{x}/{y}.png?key=abc');
  });
});
