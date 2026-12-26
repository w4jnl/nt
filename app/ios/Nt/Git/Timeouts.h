// git_libgit2_opts takes a variable argument list, which Swift cannot call.

/// nt_git_timeouts sets how long libgit2 waits to connect and for an answer, in milliseconds;
/// 0 when it took them.
int nt_git_timeouts(int connect, int answer);
