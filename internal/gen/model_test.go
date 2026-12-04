package gen

import (
	"reflect"
	"testing"
)

func TestAnalyze_TransportUnset(t *testing.T) {
	got := analyzeErr(t, map[string]string{"shop/order.proto": shopService})
	mustContain(t, got, "shop: no file sets transport")
}

func TestAnalyze_TransportSetTwice(t *testing.T) {
	got := analyzeErr(t, map[string]string{
		"shop/order.proto": shopService,
		"shop/a.proto":     shopDeployment,
		"shop/b.proto":     shopDeployment,
	})
	mustContain(t, got, "shop: transport is set in more than one file: shop/a.proto, shop/b.proto")
}

func TestAnalyze_TransportInNestedDirectory(t *testing.T) {
	got := analyzeErr(t, map[string]string{
		"shop/order.proto":             shopService,
		"shop/deployment.proto":        shopDeployment,
		"shop/internal/settings.proto": header + "package shop.internal;\noption (mesh.transport) = \"http\";\n",
	})
	mustContain(t, got, "shop/internal/settings.proto: transport is set in a nested directory; only a file directly in shop/ sets it")
}

func TestAnalyze_StreamingRPC(t *testing.T) {
	got := analyzeErr(t, map[string]string{
		"shop/deployment.proto": shopDeployment,
		"shop/watch.proto": header + `package shop;
option go_package = "example.com/definitions/shop";
message Event {}
service WatchService { rpc Watch(Event) returns (stream Event); }
`,
	})
	mustContain(t, got, "shop/watch.proto: WatchService.Watch streams")
}

func TestAnalyze_ClientStreamingRPC(t *testing.T) {
	got := analyzeErr(t, map[string]string{
		"shop/deployment.proto": shopDeployment,
		"shop/upload.proto": header + `package shop;
option go_package = "example.com/definitions/shop";
message Chunk {}
service UploadService { rpc Upload(stream Chunk) returns (Chunk); }
`,
	})
	mustContain(t, got, "shop/upload.proto: UploadService.Upload streams")
}

func TestAnalyze_ServiceAtDefinitionsRoot(t *testing.T) {
	got := analyzeErr(t, map[string]string{"order.proto": shopService})
	mustContain(t, got, "order.proto: a file that declares a service must live in a directory under the definitions root")
}

func TestAnalyze_TransportAtDefinitionsRoot(t *testing.T) {
	got := analyzeErr(t, map[string]string{
		"deployment.proto":      shopDeployment,
		"shop/order.proto":      shopService,
		"shop/deployment.proto": shopDeployment,
	})
	mustContain(t, got, "deployment.proto: transport applies to a top-level directory; a file at the definitions root does not set it")
}

func TestAnalyze_FileWithoutPackage(t *testing.T) {
	got := analyzeErr(t, map[string]string{
		"shop/order.proto":      shopService,
		"shop/deployment.proto": shopDeployment,
		"common/id.proto":       "syntax = \"proto3\";\nmessage Id {}\n",
	})
	if got != "common/id.proto: declares no package" {
		t.Fatalf("got:\n%s", got)
	}
}

func TestAnalyze_OptionsFileMissingFromTheSet(t *testing.T) {
	got := analyzeErr(t, map[string]string{"common/id.proto": "syntax = \"proto3\";\npackage common;\nmessage Id {}\n"})
	if got != "mesh/options.proto is not in the descriptor set; no definitions file imports it" {
		t.Fatalf("got:\n%s", got)
	}
}

func TestAnalyze_MessagesOnlyFileAtRootIsAllowed(t *testing.T) {
	m := analyze(t, map[string]string{
		"shared.proto":          "syntax = \"proto3\";\npackage shared;\nmessage Id { string value = 1; }\n",
		"shop/order.proto":      shopService,
		"shop/deployment.proto": shopDeployment,
	})
	if len(m.Directories) != 1 || m.Directories[0].Path != "shop" {
		t.Fatalf("directories %+v", m.Directories)
	}
}

func TestAnalyze_ReportsEveryErrorOnItsOwnLine(t *testing.T) {
	got := analyzeErr(t, map[string]string{
		"shop/order.proto": shopService,
		"billing/invoice.proto": header + `package billing;
option go_package = "example.com/definitions/billing";
message Invoice {}
service InvoiceService { rpc Get(Invoice) returns (Invoice); }
`,
	})
	if got != "billing: no file sets transport; exactly one file directly in billing/ must set option (mesh.transport)\n"+
		"shop: no file sets transport; exactly one file directly in shop/ must set option (mesh.transport)" {
		t.Fatalf("got:\n%s", got)
	}
}

func TestAnalyze_NestedDirectoryInheritsTransport(t *testing.T) {
	m := analyze(t, map[string]string{
		"shop/deployment.proto": shopDeployment,
		"shop/internal/audit.proto": header + `package shop.internal;
option go_package = "example.com/definitions/shop/internal";
message Entry {}
service AuditService { rpc Record(Entry) returns (Entry); }
`,
	})
	if len(m.Directories) != 1 {
		t.Fatalf("directories %+v", m.Directories)
	}
	d := m.Directories[0]
	if d.Path != "shop/internal" || d.Transport != "nats" {
		t.Fatalf("directory %+v", d)
	}
}

func TestAnalyze_KindDefaultsToRouteWithoutConsumerGroup(t *testing.T) {
	m := analyze(t, map[string]string{"shop/order.proto": shopService, "shop/deployment.proto": shopDeployment})
	place := m.Directories[0].Services[0].Methods[0]
	if place.Name != "Place" || place.Kind != Route || place.ConsumerGroup != "" {
		t.Fatalf("method %+v", place)
	}
}

func TestAnalyze_KindTopicWithConsumerGroup(t *testing.T) {
	m := analyze(t, map[string]string{"shop/order.proto": shopService, "shop/deployment.proto": shopDeployment})
	placed := m.Directories[0].Services[0].Methods[1]
	if placed.Name != "Placed" || placed.Kind != Topic || placed.ConsumerGroup != "audit" {
		t.Fatalf("method %+v", placed)
	}
}

func TestAnalyze_MessageReferencesCarryTheirFile(t *testing.T) {
	m := analyze(t, map[string]string{"shop/order.proto": shopService, "shop/deployment.proto": shopDeployment})
	out := m.Directories[0].Services[0].Methods[1].Output
	want := MessageRef{FullName: "google.protobuf.Empty", Package: "google.protobuf", File: "google/protobuf/empty.proto", GoPackage: "google.golang.org/protobuf/types/known/emptypb"}
	if !reflect.DeepEqual(out, want) {
		t.Fatalf("output %+v", out)
	}
}

func TestAnalyze_MessagesOnlyDirectoryGetsNoDirectory(t *testing.T) {
	m := analyze(t, map[string]string{
		"shop/order.proto":      shopService,
		"shop/deployment.proto": shopDeployment,
		"shop/types/id.proto":   "syntax = \"proto3\";\npackage shop.types;\nmessage Id {}\n",
		"common/id.proto":       "syntax = \"proto3\";\npackage common;\nmessage Id {}\n",
	})
	if len(m.Directories) != 1 || m.Directories[0].Path != "shop" {
		t.Fatalf("directories %+v", m.Directories)
	}
}

func TestModel_TransportsSortedAndUnique(t *testing.T) {
	m := &Model{Directories: []Directory{{Transport: "nats"}, {Transport: "http"}, {Transport: "nats"}}}
	got := m.Transports()
	if len(got) != 2 || got[0] != "http" || got[1] != "nats" {
		t.Fatalf("transports %v", got)
	}
}

func TestAnalyze_RootPrefixSetTwiceInOneDirectory(t *testing.T) {
	got := analyzeErr(t, map[string]string{
		"shop/deployment.proto": shopDeployment + "option (mesh.root_prefix) = \"Shop\";\n",
		"shop/order.proto":      shopService + "option (mesh.root_prefix) = \"Shop\";\n",
	})
	if got != "shop: root_prefix is set in more than one file: shop/deployment.proto, shop/order.proto" {
		t.Fatalf("got:\n%s", got)
	}
}

func TestAnalyze_RootPrefixThatIsNotAnIdentifier(t *testing.T) {
	got := analyzeErr(t, map[string]string{
		"shop/deployment.proto": shopDeployment + "option (mesh.root_prefix) = \"shop_\";\n",
		"shop/order.proto":      shopService,
	})
	if got != `shop/deployment.proto: root_prefix "shop_" is not an identifier; an uppercase ASCII letter followed by ASCII letters and digits is expected` {
		t.Fatalf("got:\n%s", got)
	}
}

func TestAnalyze_TransportOptionsAsWritten(t *testing.T) {
	m := analyze(t, map[string]string{
		"shop/deployment.proto": shopDeployment,
		"shop/order.proto": header + `package shop;
message Order {}
service OrderService {
  rpc Place(Order) returns (Order) {
    option (mesh.transport_option) = { key: "stream" value: "ORDERS" };
    option (mesh.transport_option) = { key: "ack_wait" value: "" };
  }
}
`,
	})
	got := m.Directories[0].Services[0].Methods[0].TransportOptions
	want := map[string]string{"stream": "ORDERS", "ack_wait": ""}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("transport options %v", got)
	}
}

func TestAnalyze_TransportOptionKeySetTwice(t *testing.T) {
	got := analyzeErr(t, map[string]string{
		"shop/deployment.proto": shopDeployment,
		"shop/order.proto": header + `package shop;
message Order {}
service OrderService {
  rpc Place(Order) returns (Order) {
    option (mesh.transport_option) = { key: "stream" value: "A" };
    option (mesh.transport_option) = { key: "stream" value: "B" };
  }
}
`,
	})
	if got != `shop/order.proto: OrderService.Place: transport_option key "stream" is set more than once` {
		t.Fatalf("got:\n%s", got)
	}
}

func TestAnalyze_TransportOptionKeyTransport(t *testing.T) {
	got := analyzeErr(t, map[string]string{
		"shop/deployment.proto": shopDeployment,
		"shop/order.proto": header + `package shop;
message Order {}
service OrderService {
  rpc Place(Order) returns (Order) {
    option (mesh.transport_option) = { key: "transport" value: "http" };
  }
}
`,
	})
	if got != `shop/order.proto: OrderService.Place: transport_option key "transport" is not allowed; the target's transport comes from the directory's (mesh.transport) option` {
		t.Fatalf("got:\n%s", got)
	}
}

func TestAnalyze_TransportOptionKeyConsumerGroup(t *testing.T) {
	got := analyzeErr(t, map[string]string{
		"shop/deployment.proto": shopDeployment,
		"shop/order.proto": header + `package shop;
message Order {}
service OrderService {
  rpc Place(Order) returns (Order) {
    option (mesh.transport_option) = { key: "consumer_group" value: "audit" };
  }
}
`,
	})
	if got != `shop/order.proto: OrderService.Place: transport_option key "consumer_group" is not allowed; the consumer group is set with option (mesh.consumer_group)` {
		t.Fatalf("got:\n%s", got)
	}
}

func TestAnalyze_TemplateSettingsReachMethod(t *testing.T) {
	m := analyze(t, map[string]string{
		"shop/deployment.proto": shopDeployment,
		"shop/templates.proto": header + `package shop;
option (mesh.template_definition) = {
  name: "ordered_events"
  kind: TOPIC
  consumer_group: "none"
  transport_option: { key: "ack_policy" value: "none" }
};
`,
		"shop/order.proto": header + `package shop;
import "google/protobuf/empty.proto";
message Order {}
service OrderService {
  rpc Placed(Order) returns (google.protobuf.Empty) {
    option (mesh.template) = "ordered_events";
  }
}
`,
	})
	placed := m.Directories[0].Services[0].Methods[0]
	if placed.Kind != Topic || placed.ConsumerGroup != "none" {
		t.Fatalf("method %+v", placed)
	}
	if want := map[string]string{"ack_policy": "none"}; !reflect.DeepEqual(placed.TransportOptions, want) {
		t.Fatalf("transport options %v", placed.TransportOptions)
	}
}

func TestAnalyze_MethodKindTakesPrecedenceOverTemplate(t *testing.T) {
	m := analyze(t, map[string]string{
		"shop/deployment.proto": shopDeployment,
		"shop/templates.proto": header + `package shop;
option (mesh.template_definition) = { name: "events" kind: TOPIC };
`,
		"shop/order.proto": header + `package shop;
message Order {}
service OrderService {
  rpc Place(Order) returns (Order) {
    option (mesh.template) = "events";
    option (mesh.kind) = ROUTE;
  }
}
`,
	})
	if place := m.Directories[0].Services[0].Methods[0]; place.Kind != Route {
		t.Fatalf("method %+v", place)
	}
}

func TestAnalyze_MethodConsumerGroupTakesPrecedenceOverTemplate(t *testing.T) {
	m := analyze(t, map[string]string{
		"shop/deployment.proto": shopDeployment,
		"shop/templates.proto": header + `package shop;
option (mesh.template_definition) = { name: "events" consumer_group: "none" };
`,
		"shop/order.proto": header + `package shop;
message Order {}
service OrderService {
  rpc Place(Order) returns (Order) {
    option (mesh.template) = "events";
    option (mesh.consumer_group) = "audit";
  }
}
`,
	})
	if place := m.Directories[0].Services[0].Methods[0]; place.ConsumerGroup != "audit" {
		t.Fatalf("method %+v", place)
	}
}

func TestAnalyze_MethodTransportOptionTakesPrecedenceOverTemplate(t *testing.T) {
	m := analyze(t, map[string]string{
		"shop/deployment.proto": shopDeployment,
		"shop/templates.proto": header + `package shop;
option (mesh.template_definition) = {
  name: "events"
  transport_option: { key: "ack_policy" value: "none" }
  transport_option: { key: "deliver_policy" value: "all" }
};
`,
		"shop/order.proto": header + `package shop;
message Order {}
service OrderService {
  rpc Place(Order) returns (Order) {
    option (mesh.template) = "events";
    option (mesh.transport_option) = { key: "deliver_policy" value: "new" };
  }
}
`,
	})
	got := m.Directories[0].Services[0].Methods[0].TransportOptions
	want := map[string]string{"ack_policy": "none", "deliver_policy": "new"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("transport options %v", got)
	}
}

func TestAnalyze_TemplateFromAnotherTopLevelDirectory(t *testing.T) {
	m := analyze(t, map[string]string{
		"shop/deployment.proto": shopDeployment,
		"common/templates.proto": header + `package common;
option (mesh.template_definition) = {
  name: "events"
  transport_option: { key: "ack_policy" value: "none" }
};
`,
		"shop/order.proto": header + `package shop;
message Order {}
service OrderService {
  rpc Place(Order) returns (Order) { option (mesh.template) = "events"; }
}
`,
	})
	got := m.Directories[0].Services[0].Methods[0].TransportOptions
	if want := map[string]string{"ack_policy": "none"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("transport options %v", got)
	}
}

func TestAnalyze_TemplateTransportOptionKeySetTwice(t *testing.T) {
	got := analyzeErr(t, map[string]string{
		"shop/deployment.proto": shopDeployment,
		"shop/order.proto":      shopService,
		"shop/templates.proto": header + `package shop;
option (mesh.template_definition) = {
  name: "events"
  transport_option: { key: "stream" value: "A" }
  transport_option: { key: "stream" value: "B" }
};
`,
	})
	if got != `shop/templates.proto: template "events": transport_option key "stream" is set more than once` {
		t.Fatalf("got:\n%s", got)
	}
}

func TestAnalyze_TemplateTransportOptionKeyTransport(t *testing.T) {
	got := analyzeErr(t, map[string]string{
		"shop/deployment.proto": shopDeployment,
		"shop/order.proto":      shopService,
		"shop/templates.proto": header + `package shop;
option (mesh.template_definition) = {
  name: "events"
  transport_option: { key: "transport" value: "http" }
};
`,
	})
	if got != `shop/templates.proto: template "events": transport_option key "transport" is not allowed; the target's transport comes from the directory's (mesh.transport) option` {
		t.Fatalf("got:\n%s", got)
	}
}

func TestAnalyze_TemplateTransportOptionKeyConsumerGroup(t *testing.T) {
	got := analyzeErr(t, map[string]string{
		"shop/deployment.proto": shopDeployment,
		"shop/order.proto":      shopService,
		"shop/templates.proto": header + `package shop;
option (mesh.template_definition) = {
  name: "events"
  transport_option: { key: "consumer_group" value: "audit" }
};
`,
	})
	if got != `shop/templates.proto: template "events": transport_option key "consumer_group" is not allowed; the consumer group is set with the template's consumer_group field` {
		t.Fatalf("got:\n%s", got)
	}
}

func TestAnalyze_UndefinedTemplate(t *testing.T) {
	got := analyzeErr(t, map[string]string{
		"shop/deployment.proto": shopDeployment,
		"shop/order.proto": header + `package shop;
message Order {}
service OrderService {
  rpc Place(Order) returns (Order) { option (mesh.template) = "events"; }
}
`,
	})
	if got != `shop/order.proto: OrderService.Place: template "events" is not defined by any file` {
		t.Fatalf("got:\n%s", got)
	}
}

func TestAnalyze_TemplateNameDefinedTwice(t *testing.T) {
	got := analyzeErr(t, map[string]string{
		"shop/deployment.proto": shopDeployment,
		"shop/order.proto":      shopService,
		"shop/a.proto":          header + "package shop;\noption (mesh.template_definition) = { name: \"events\" };\n",
		"common/b.proto":        header + "package common;\noption (mesh.template_definition) = { name: \"events\" };\n",
	})
	if got != `template "events" is defined more than once: common/b.proto, shop/a.proto` {
		t.Fatalf("got:\n%s", got)
	}
}
