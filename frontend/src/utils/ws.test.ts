import { describe, expect, it } from 'vitest';
import { WS_TOKEN_SUBPROTOCOL, buildWSProtocols } from './ws';

describe('websocket subprotocol helpers', () => {
  it('carries the token as the second subprotocol instead of the URL', () => {
    expect(buildWSProtocols('tok.en')).toEqual([WS_TOKEN_SUBPROTOCOL, 'tok.en']);
    expect(WS_TOKEN_SUBPROTOCOL).toBe('starbyte.v1');
  });
});
