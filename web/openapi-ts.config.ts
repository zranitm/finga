// The REST types and their valibot schemas, written from the server's contract into src/protocol/gen/rest.
// npm run gen runs this after buf generate, which cleans src/protocol/gen first.
import { defineConfig } from '@hey-api/openapi-ts';

export default defineConfig({
  input: '../server/api/openapi.yaml',
  output: { path: 'src/protocol/gen/rest' },
  plugins: ['@hey-api/typescript', 'valibot'],
});
