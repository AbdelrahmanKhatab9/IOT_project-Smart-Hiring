import { existsSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

export async function resolve(specifier, context, nextResolve) {
  if ((specifier.startsWith('./') || specifier.startsWith('../')) && !/\.[a-z]+$/i.test(specifier)) {
    const parentPath = context.parentURL ? fileURLToPath(context.parentURL) : '';
    if (parentPath) {
      const candidate = new URL(`${specifier}.js`, context.parentURL);
      if (existsSync(candidate)) {
        return nextResolve(candidate.href, context);
      }
    }
  }
  return nextResolve(specifier, context);
}
