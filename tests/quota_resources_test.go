package tests

import (
	"fmt"
	"strings"
	"testing"
)

type quotaResourcesOption struct {
	names []string
}

func (opt quotaResourcesOption) apply(options *serverOptions) {
	options.quotaResources = opt.names
}

// withQuotaResources sets the quota resources advertised as QUOTA=RES-<name>.
func withQuotaResources(names ...string) serverOption {
	return quotaResourcesOption{names: append([]string{}, names...)}
}

func TestQuotaResourcesAdvertisedAfterLogin(t *testing.T) {
	runOneToOneTest(t, defaultServerOptions(t), func(c *testConnection, _ *testSession) {
		c.C("A001 CAPABILITY").Sx(`^\* CAPABILITY [^Q]*\r\n`).OK("A001")
		c.C("A002 LOGIN user pass").Sx(`^A002 OK \[CAPABILITY .*QUOTA QUOTA=RES-STORAGE QUOTASET.*\] Logged in`)
	})
}

func TestQuotaResourcesOption(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t, withQuotaResources("storage", "MESSAGE")), func(c *testConnection, _ *testSession) {
		c.C("A001 CAPABILITY").Sx(` QUOTA QUOTA=RES-MESSAGE QUOTA=RES-STORAGE QUOTASET `).OK("A001")
	})
}

func TestStatusDeletedStorage(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, _ *testSession) {
		small := buildRFC5322TestLiteral("To: 1@pm.me")
		big := buildRFC5322TestLiteral("To: 2@pm.me") + strings.Repeat("x", 3000)

		c.C("A001 CREATE Work").OK("A001")
		c.doAppend("Work", small, `\Deleted`).expect("OK")
		c.doAppend("Work", big, `\Deleted`).expect("OK")
		c.doAppend("Work", small).expect("OK")

		want := (len(small) + len(big) + 1023) / 1024

		c.C("A002 STATUS Work (MESSAGES DELETED DELETED-STORAGE)")
		c.S(fmt.Sprintf(`* STATUS "Work" (MESSAGES 3 DELETED 2 DELETED-STORAGE %v)`, want))
		c.OK("A002")

		c.C("A003 SELECT Work").OK("A003")
		c.C(`A004 STORE 1 -FLAGS (\Deleted)`).OK("A004")

		c.C("A005 STATUS Work (DELETED DELETED-STORAGE)")
		c.S(fmt.Sprintf(`* STATUS "Work" (DELETED 1 DELETED-STORAGE %v)`, (len(big)+1023)/1024))
		c.OK("A005")

		c.C("A006 EXPUNGE").OK("A006")

		c.C("A007 STATUS Work (DELETED DELETED-STORAGE)")
		c.S(`* STATUS "Work" (DELETED 0 DELETED-STORAGE 0)`)
		c.OK("A007")
	})
}
