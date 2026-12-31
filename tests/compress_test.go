package tests

import (
	"bufio"
	"compress/flate"
	"io"
	"net"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

type compressOption struct{}

func (compressOption) apply(options *serverOptions) {
	options.compress = true
}

// withCompress offers COMPRESS=DEFLATE.
func withCompress() serverOption {
	return compressOption{}
}

type deflateClient struct {
	tb testing.TB
	w  *flate.Writer
	r  *bufio.Reader
}

func (c *deflateClient) command(line string) {
	_, err := c.w.Write([]byte(line + "\r\n"))
	require.NoError(c.tb, err)
	require.NoError(c.tb, c.w.Flush())
}

func (c *deflateClient) until(tag string) []string {
	var lines []string

	for {
		line, err := c.r.ReadString('\n')
		require.NoError(c.tb, err)

		lines = append(lines, strings.TrimRight(line, "\r\n"))

		if strings.HasPrefix(line, tag+" ") {
			return lines
		}
	}
}

func readUntilTag(tb testing.TB, r *bufio.Reader, tag string) string {
	for {
		line, err := r.ReadString('\n')
		require.NoError(tb, err)

		if strings.HasPrefix(line, tag+" ") {
			return strings.TrimRight(line, "\r\n")
		}
	}
}

func TestCompress(t *testing.T) {
	runServer(t, defaultServerOptions(t, withCompress()), func(s *testSession) {
		conn, err := net.Dial(s.listener.Addr().Network(), s.listener.Addr().String())
		require.NoError(t, err)
		defer func() { _ = conn.Close() }()

		raw := bufio.NewReader(conn)

		_, err = raw.ReadString('\n')
		require.NoError(t, err)

		write := func(line string) {
			_, err := conn.Write([]byte(line + "\r\n"))
			require.NoError(t, err)
		}

		write("A001 COMPRESS DEFLATE")
		require.Regexp(t, `^A001 BAD`, readUntilTag(t, raw, "A001"))

		write("A002 LOGIN user pass")
		require.Regexp(t, `^A002 OK`, readUntilTag(t, raw, "A002"))

		write("A003 CAPABILITY")
		require.Contains(t, readUntilTagWithLines(t, raw, "A003"), "COMPRESS=DEFLATE")

		write("A004 COMPRESS GZIP")
		require.Regexp(t, `^A004 BAD`, readUntilTag(t, raw, "A004"))

		write("A005 COMPRESS DEFLATE")
		require.Regexp(t, `^A005 OK`, readUntilTag(t, raw, "A005"))

		w, err := flate.NewWriter(conn, flate.DefaultCompression)
		require.NoError(t, err)

		c := &deflateClient{tb: t, w: w, r: bufio.NewReader(flate.NewReader(raw))}

		c.command("A006 NOOP")
		require.Regexp(t, `^A006 OK`, c.until("A006")[0])

		c.command("A007 SELECT INBOX")
		lines := c.until("A007")
		require.Regexp(t, `^A007 OK`, lines[len(lines)-1])
		require.Contains(t, strings.Join(lines, "\n"), "* 0 EXISTS")

		literal := buildRFC5322TestLiteral("To: 1@pm.me")
		c.command("A008 APPEND INBOX {" + strconv.Itoa(len(literal)) + "+}")
		c.command(literal)
		lines = c.until("A008")
		require.Regexp(t, `^A008 OK`, lines[len(lines)-1])

		c.command("A009 FETCH 1 (BODY.PEEK[HEADER.FIELDS (To)])")
		lines = c.until("A009")
		require.Contains(t, strings.Join(lines, "\n"), "To: 1@pm.me")

		c.command("A010 COMPRESS DEFLATE")
		require.Regexp(t, `^A010 BAD`, c.until("A010")[0])

		c.command("A011 LOGOUT")
		lines = c.until("A011")
		require.Regexp(t, `^A011 OK`, lines[len(lines)-1])

		_, err = c.r.ReadString('\n')
		require.ErrorIs(t, err, io.ErrUnexpectedEOF)
	})
}

func TestCompressNotOfferedByDefault(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, _ *testSession) {
		c.C("A001 COMPRESS DEFLATE").BAD("A001")
		c.C("A002 NOOP").OK("A002")
	})
}

func readUntilTagWithLines(tb testing.TB, r *bufio.Reader, tag string) string {
	var lines []string

	for {
		line, err := r.ReadString('\n')
		require.NoError(tb, err)

		lines = append(lines, line)

		if strings.HasPrefix(line, tag+" ") {
			return strings.Join(lines, "")
		}
	}
}

func TestCompressOverTLS(t *testing.T) {
	runOneToOneTest(t, defaultServerOptions(t, withCompress()), func(c *testConnection, _ *testSession) {
		c.C("A001 STARTTLS").OK("A001")
		c.upgradeConnection()

		c.C("A002 LOGIN user pass").OK("A002")
		c.C("A003 COMPRESS DEFLATE").OK("A003")

		w, err := flate.NewWriter(c.conn, flate.DefaultCompression)
		require.NoError(t, err)

		d := &deflateClient{tb: t, w: w, r: bufio.NewReader(flate.NewReader(c.conn))}

		d.command("A004 STARTTLS")
		require.Regexp(t, `^A004 (BAD|NO)`, d.until("A004")[0])

		d.command("A005 SELECT INBOX")
		lines := d.until("A005")
		require.Regexp(t, `^A005 OK`, lines[len(lines)-1])

		d.command("A006 UNAUTHENTICATE")
		lines = d.until("A006")
		require.Regexp(t, `^A006 OK`, lines[len(lines)-1])

		d.command("A007 CAPABILITY")
		lines = d.until("A007")
		require.NotContains(t, strings.Join(lines, "\n"), "LOGINDISABLED")

		d.command("A008 LOGIN user pass")
		lines = d.until("A008")
		require.Regexp(t, `^A008 OK`, lines[len(lines)-1])
	})
}
