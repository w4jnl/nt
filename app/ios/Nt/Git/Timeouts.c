#include "Timeouts.h"
#include <git2.h>

int nt_git_timeouts(int connect, int answer) {
	int err = git_libgit2_opts(GIT_OPT_SET_SERVER_CONNECT_TIMEOUT, connect);
	return err < 0 ? err : git_libgit2_opts(GIT_OPT_SET_SERVER_TIMEOUT, answer);
}
