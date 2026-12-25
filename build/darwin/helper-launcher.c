// postilaatikko-helper inside the macOS app. The app program contains the whole
// helper, so this only starts it, under the helper's name: main() in
// helper_role_darwin.go then runs the helper and no window.
//
// It is a real program and not a link: launchd remembers which signed program a
// login item starts, a link would be signed as the app itself, and packing with
// zip turns a link into a second copy of the app.
#include <errno.h>
#include <libgen.h>
#include <limits.h>
#include <mach-o/dyld.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>

int main(int argc, char *argv[]) {
	char started[PATH_MAX], self[PATH_MAX], folder[PATH_MAX], app[PATH_MAX], helper[PATH_MAX];
	uint32_t size = sizeof started;
	if (argc < 1 || _NSGetExecutablePath(started, &size) != 0 || realpath(started, self) == NULL ||
	    dirname_r(self, folder) == NULL ||
	    snprintf(app, sizeof app, "%s/postilaatikko", folder) >= (int)sizeof app ||
	    snprintf(helper, sizeof helper, "%s/postilaatikko-helper", folder) >= (int)sizeof helper) {
		fprintf(stderr, "postilaatikko-helper: cannot find the Postilaatikko app it belongs to\n");
		return 1;
	}
	argv[0] = helper; // always spelled the same, however this was started
	execv(app, argv);
	fprintf(stderr, "postilaatikko-helper: cannot start the Postilaatikko app it belongs to: %s: %s\n", app,
	        strerror(errno));
	return 1;
}
