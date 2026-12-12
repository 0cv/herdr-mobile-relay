import { semverTuple } from './updates';

export const MANAGED_UPDATE_COMMAND = 'HERDR_MOBILE_RELAY_NO_AUTO_SETUP=1 herdr plugin install 0cv/herdr-mobile-relay --yes';
export const CHECKOUT_UPDATE_COMMAND = 'git pull --ff-only && make service-install';

export function standaloneUpdateCommand(version: string): string {
  if (!semverTuple(version)) return '';
  return `(d="$(mktemp -d)" && trap 'rm -rf "$d"' EXIT && curl -fsSLo "$d/install.sh" https://raw.githubusercontent.com/0cv/herdr-mobile-relay/v${version}/install.sh && sh "$d/install.sh" ${version})`;
}
