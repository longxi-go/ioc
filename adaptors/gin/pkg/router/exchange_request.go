// Copyright © 2026-present the longxi-go/ioc authors. All rights reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     https://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package router

import (
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/longxi-go/gosr/pkg/web"
)

const (
	tcpNetworkName     = "tcp"
	unknownNetworkName = "unknown"
)

type requestAdapter struct {
	request *http.Request
	body    io.Reader
}

func newRequestAdapter(request *http.Request) requestAdapter {
	var body io.Reader = request.Body
	if request.Body == nil {
		body = strings.NewReader("")
	}
	return requestAdapter{
		request: request,
		body:    body,
	}
}

func (r requestAdapter) Method() string {
	return r.request.Method
}

func (r requestAdapter) URL() url.URL {
	if r.request.URL == nil {
		return url.URL{}
	}
	return *r.request.URL
}

func (r requestAdapter) Header() web.Header {
	return requestHeader{
		header: r.request.Header,
	}
}

func (r requestAdapter) Body() io.Reader {
	return r.body
}

func (r requestAdapter) RemoteAddr() net.Addr {
	return remoteAddressFrom(r.request.RemoteAddr)
}

type remoteAddress struct {
	network string
	value   string
}

func remoteAddressFrom(value string) net.Addr {
	if value == "" {
		return nil
	}
	network := unknownNetworkName
	_, port, err := net.SplitHostPort(value)
	if err == nil {
		if _, err := strconv.ParseUint(port, 10, 16); err == nil {
			network = tcpNetworkName
		}
	}
	return remoteAddress{
		network: network,
		value:   value,
	}
}

func (a remoteAddress) Network() string {
	return a.network
}

func (a remoteAddress) String() string {
	return a.value
}

type requestHeader struct {
	header http.Header
}

var _ web.Header = requestHeader{}

func (h requestHeader) Get(name string) string {
	values := headerValues(h.header, name)
	if len(values) == 0 {
		return ""
	}
	return values[0]
}

func (h requestHeader) Values(name string) []string {
	return headerValues(h.header, name)
}

func (h requestHeader) Names() []string {
	return headerNames(h.header)
}

func (requestHeader) Set(string, string) error {
	return web.ErrReadOnlyHeader
}

func (requestHeader) Add(string, string) error {
	return web.ErrReadOnlyHeader
}

func (requestHeader) Delete(string) error {
	return web.ErrReadOnlyHeader
}
