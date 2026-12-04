# Options


The Proto Service Mesh API uses protobuf's `Options` feature to specify details about the services defined in `.proto`
files that cannot be specified by the protobuf syntax otherwise. These details include the `transport` intended to be used
for any given set of services, the `Kind` a `Target` and `Endpoint`/`Subscriber` generated from a service `rpc` method
should be, a default `consumer_group` for any given `rpc` method, and the transport settings each `Target` carries.
Templates let many methods share one set of these method options. Deployment groups are not set in definitions. A
`deployment_group` is the configuration of the `RPCRuntime` that serves the services, as described under
[RPCRuntime](runtime-types.md#rpcruntime).

These options are defined in `mesh/options.proto` in this repository, and are as follows:

```proto
syntax = "proto3";
package mesh;
import "google/protobuf/descriptor.proto";

option go_package = "github.com/Paymentbox-com/proto-service-mesh-go/meshoptions";

enum Kind {
  ROUTE = 0;
  TOPIC = 1;
}

extend google.protobuf.MethodOptions {
  Kind kind = 50001;
  string consumer_group = 50002;
  repeated TransportOption transport_option = 50003;
  string template = 50006;
}

extend google.protobuf.FileOptions {
  string transport = 50004;
  string root_prefix = 50005;
  repeated Template template_definition = 50007;
}

message TransportOption {
  string key = 1;
  string value = 2;
}

message Template {
  string name = 1;
  optional Kind kind = 2;
  optional string consumer_group = 3;
  repeated TransportOption transport_option = 4;
}
```

| option             | set on   | meaning                                                                                 | default                |
|--------------------|----------|-----------------------------------------------------------------------------------------|------------------------|
| `kind`             | a method | `ROUTE` replies to each request; `TOPIC` does not reply                                 | `ROUTE`                |
| `consumer_group`   | a method | the default `consumer_group` of the `Endpoint` or `Subscriber` generated from it, which an application can override when it registers the service | the `deployment_group` of the runtime that serves it |
| `transport`        | a file   | the transport the file's top-level directory is served over, as a string a library resolves at runtime; this specification does not enumerate transports | none; required |
| `root_prefix`      | a file   | a prefix for every name the file's directory adds to a root package or module (see [Root Package](generated-code.md#root-package)); a nested directory without its own uses its top-level directory's | none |
| `transport_option` | a method, any number of times | a transport setting, as a key and a value, that the `Target` generated from the method carries, described under [Transport Options](#transport-options) | none |
| `template`         | a method | the name of the template whose settings the method uses, described under [Templates](#templates) | none |
| `template_definition` | a file, any number of times | a template that any method can name, described under [Templates](#templates) | none |

No option is defined at the service or method level for `transport`, so a service cannot be split across different
transports, which is by design. The file options are intended to be set in their own file within the top-level directory
to which they apply, such as `deployment.proto`.

Importing and using these options in your own `.proto` files is done like this. The examples also set `go_package`,
which every definitions file sets when Go code is generated from it.

```proto
// definitions/shop/deployment.proto: the directory's settings and nothing else
syntax = "proto3";
package shop;
import "mesh/options.proto";

option go_package = "example.com/definitions/shop";
option (mesh.transport) = "nats";
```

```proto
// definitions/shop/order.proto
syntax = "proto3";
package shop;
import "mesh/options.proto";
import "google/protobuf/empty.proto";

option go_package = "example.com/definitions/shop";

message Order {
  optional string id = 1;
  optional string item = 2;
}

service OrderService {
  rpc Place(Order) returns (Order);                          // ROUTE by default
  rpc Placed(Order) returns (google.protobuf.Empty) {
    option (mesh.kind) = TOPIC;
    option (mesh.consumer_group) = "audit";
    option (mesh.transport_option) = { key: "stream" value: "ORDERS" };
  }
}
```

`mesh/options.proto` belongs to this specification and lives in this repository. A definitions project imports it by
that path in its own `.proto` files. Its compiled forms ship with each language-specific implementation of this
specification. The generator puts the directory of this repository at its own version on the import path of every
`protoc` run, and `proto-service-mesh-gen proto-path` prints that directory for plain `protoc` runs, as described under
[Generator](generator.md#import-path).

Until version 1.0, `mesh/options.proto` may change or remove options in a minor version. The latest version of this
specification and the generator always holds the latest version of the options it supports.

This specification uses certain proto definitions from `github.com/googleapis/googleapis`. Those definitions belong to
[googleapis](https://github.com/googleapis/googleapis), and their compiled forms are included in the language-specific
implementations of this specification. In the rare case when the definitions themselves need to be imported in a
definitions project, their path inside a checkout of `github.com/googleapis/googleapis` can be passed to `protoc` with
`-I`.

## Transport Options

A `transport_option` sets one transport setting on the `Target` generated from a method, such as the `stream` that
`Placed` sets in the example above. A method can set any number of them, each with a different key. The settings on a
`Target` are the defaults for every caller and receiver of it, as described under
[Targets](generated-code.md#targets).

This specification treats keys and values as opaque strings, and the transport defines what they mean. A value is used
as written, so `""` sets the key to `""`. No value removes a key.

`transport` is not a valid key, because the `Target`'s `transport` comes from the directory's `transport` option.
`consumer_group` is not a valid key, because the consumer group is set with the `consumer_group` method option. The
generator stops with an error for either, as listed under [Generator Errors](generator.md#generator-errors).

## Templates

A template is a named set of method options. A file defines templates with `template_definition`, and a method uses
one by naming it with `template`.

```proto
// definitions/shop/templates.proto
syntax = "proto3";
package shop;
import "mesh/options.proto";

option go_package = "example.com/definitions/shop";
option (mesh.template_definition) = {
  name: "ordered_events"
  kind: TOPIC
  consumer_group: "none"
  transport_option: { key: "ack_policy" value: "none" }
  transport_option: { key: "deliver_policy" value: "all" }
};
```

```proto
// definitions/shop/order.proto
service OrderService {
  rpc Shipped(Order) returns (google.protobuf.Empty) {
    option (mesh.template) = "ordered_events";
    option (mesh.transport_option) = { key: "stream" value: "ORDER_SHIPPED" };
    option (mesh.transport_option) = { key: "deliver_policy" value: "new" };
  }
}
```

The generator folds a template's settings into each method that names it, as if they were written on the method. The
method's own `kind`, `consumer_group`, and each of its `transport_option` keys take precedence over the template's.
`Shipped` above is a `TOPIC` method with the `consumer_group` `none` and the transport options `ack_policy=none`,
`deliver_policy=new`, and `stream=ORDER_SHIPPED`. Its own `deliver_policy` replaces the template's.

A method names at most one template.

Template names are global. Any file under the definitions directory can define templates, and a method in any directory
can use them.
