// The launcher hands the VPN's TUN descriptor to mihomo on Android.
//
// The VPN service runs mihomo from its own small process (droidvpn's
// TunService, in ":vpn"), and a Java child process has every descriptor above
// stderr closed, so the service can't pass the TUN to it. It starts this
// instead, as liblauncher.so, and sends the descriptor over a unix socket in
// the app's private folder. The launcher answers with its process ID, which
// Java can't say either, and becomes mihomo, which keeps the ID and has the
// descriptor as fd 3 (core.TunFD).
//
//     liblauncher.so <socket> <core> [argument...]
//
// In C, not Go: a Go runtime has its own descriptors, fd 3 among them.
#include <errno.h>
#include <fcntl.h>
#include <poll.h>
#include <signal.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/prctl.h>
#include <sys/socket.h>
#include <sys/stat.h>
#include <sys/un.h>
#include <unistd.h>

enum { TUN_FD = 3, WAIT_MS = 15000 };

static void fail(const char *what) {
	fprintf(stderr, "launcher: %s: %s\n", what, strerror(errno));
	exit(1);
}

static void wait_for(int fd, const char *what) {
	struct pollfd p = {.fd = fd, .events = POLLIN};
	int n;
	do n = poll(&p, 1, WAIT_MS); while (n < 0 && errno == EINTR);
	if (n == 0) errno = ETIMEDOUT;
	if (n <= 0) fail(what);
}

int main(int argc, char **argv) {
	if (argc < 3) {
		fprintf(stderr, "usage: %s <socket> <core> [argument...]\n", argv[0]);
		return 2;
	}
	// If the VPN's process dies, its core goes with it instead of holding
	// the TUN open. It lasts through the exec.
	if (prctl(PR_SET_PDEATHSIG, SIGKILL) != 0) fail("prctl");

	struct sockaddr_un addr = {.sun_family = AF_UNIX};
	if (strlen(argv[1]) >= sizeof addr.sun_path) {
		errno = ENAMETOOLONG;
		fail(argv[1]);
	}
	strcpy(addr.sun_path, argv[1]);
	unlink(argv[1]);
	int l = socket(AF_UNIX, SOCK_STREAM | SOCK_CLOEXEC, 0);
	if (l < 0) fail("socket");
	mode_t old = umask(0177);
	if (bind(l, (struct sockaddr *)&addr, sizeof addr) != 0) fail("bind");
	umask(old);
	if (listen(l, 1) != 0) fail("listen");
	wait_for(l, "waiting for the VPN service");
	int c = accept4(l, NULL, NULL, SOCK_CLOEXEC);
	if (c < 0) fail("accept");
	unlink(argv[1]);

	wait_for(c, "waiting for the TUN descriptor");
	char byte;
	struct iovec iov = {.iov_base = &byte, .iov_len = 1};
	union {
		struct cmsghdr align;
		char buf[CMSG_SPACE(sizeof(int))];
	} control;
	struct msghdr msg = {.msg_iov = &iov, .msg_iovlen = 1, .msg_control = control.buf, .msg_controllen = sizeof control.buf};
	if (recvmsg(c, &msg, MSG_CMSG_CLOEXEC) != 1) fail("receive the TUN descriptor");
	struct cmsghdr *h = CMSG_FIRSTHDR(&msg);
	if (h == NULL || h->cmsg_level != SOL_SOCKET || h->cmsg_type != SCM_RIGHTS || h->cmsg_len != CMSG_LEN(sizeof(int))) {
		errno = EBADMSG;
		fail("receive the TUN descriptor");
	}
	int tun;
	memcpy(&tun, CMSG_DATA(h), sizeof tun);

	// Big-endian, as Java's DataInputStream reads it.
	uint32_t pid = __builtin_bswap32((uint32_t)getpid());
	if (write(c, &pid, sizeof pid) != sizeof pid) fail("answer the VPN service");

	// Above TUN_FD first, so that what is there now can go. The copy at
	// TUN_FD is not close-on-exec; the rest are, and end with the exec.
	int high = fcntl(tun, F_DUPFD_CLOEXEC, TUN_FD + 1);
	if (high < 0 || dup2(high, TUN_FD) < 0) fail("keep the TUN descriptor");
	execv(argv[2], argv + 2);
	fail(argv[2]);
}
