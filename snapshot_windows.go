package main

// There are no modes such as 0600 here. A new file gets the access its folder
// gives, and other accounts cannot look into a user's profile. So what whynot
// saves in its own folder is private. With -o or WHYNOT_DIR, it is as private as
// the folder it goes to.

import (
	"fmt"
	"os"

	"golang.org/x/sys/windows"
)

// openToWrite never follows a link, whatever the caller asks. Linux refuses to
// follow one that somebody planted in a shared folder, and Windows has no such
// rule. The flag opens the link itself, so the check is about the file that was
// opened. Looking at the path before would leave time to put a link there.
func openToWrite(path string, _ bool) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|windows.O_FILE_FLAG_OPEN_REPARSE_POINT, 0o600)
	if err != nil {
		return nil, err
	}
	st, err := f.Stat()
	switch {
	case err != nil:
	case st.Mode()&os.ModeSymlink != 0:
		err = fmt.Errorf("%s is a link, and whynot does not follow links on Windows. Give the file it leads to", path)
	case st.Mode()&(os.ModeSocket|os.ModeIrregular) != 0:
		err = fmt.Errorf("%s is not a normal file", path)
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

// keepOwner leaves the new file to this account. Who may use it comes from its
// folder here, not from its owner.
func keepOwner(*os.File, os.FileInfo) error { return nil }

// mine says if an open file belongs to this account. If Windows cannot say whose
// it is, as on a drive without owners, the answer is no.
func mine(f *os.File) bool {
	sd, err := windows.GetSecurityInfo(windows.Handle(f.Fd()), windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return false
	}
	owner, _, err := sd.Owner()
	if err != nil || owner == nil {
		return false
	}
	me, err := windows.GetCurrentProcessToken().GetTokenUser()
	return err == nil && ownedBy(owner, me.User.Sid, isAdmin())
}

// ownedBy says if a file with this owner counts as mine. What a program makes
// after "Run as administrator" can belong to the whole group instead of the
// account. That does not say which administrator it was, so it only counts for a
// process that has their rights itself.
func ownedBy(owner, me *windows.SID, admin bool) bool {
	return owner.Equals(me) || (admin && owner.IsWellKnown(windows.WinBuiltinAdministratorsSid))
}

// isAdmin says if this process has the rights of an administrator. An account can
// be in the group and still not have them, until it uses "Run as administrator".
// IsMember says no then.
func isAdmin() bool {
	group, err := windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid)
	if err != nil {
		return false
	}
	in, err := windows.Token(0).IsMember(group)
	return err == nil && in
}

// closeToOthers changes nothing. The folder around it decides who can get in.
func closeToOthers(string) {}
