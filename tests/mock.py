"""Local TLS fixture for the production image. No Railway credentials required."""
import json
import ssl
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

VALUES = dict(CPU_USAGE=0.5, CPU_LIMIT=2, MEMORY_USAGE_GB=1,
              MEMORY_LIMIT_GB=2, NETWORK_RX_GB=3, NETWORK_TX_GB=4)


class Railway(BaseHTTPRequestHandler):
    def do_POST(self):
        if (self.path != "/graphql/v2" or self.headers.get("Authorization") != "Bearer smoke-token"
                or self.headers.get("Content-Type") != "application/json"):
            self.send_error(401)
            return
        req = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        op = req["query"].split()[1].split("(")[0]
        args = req["variables"]
        if op == "getEnvironmentInfo":
            env = args["environmentId"]
            if env == "bad":
                self.send_error(403)
                return
            data = {"environment": dict(id=env, name="prod", projectId="q" if env == "f" else "p")}
        elif op == "getProjectServices":
            ids = ["s"] if args["projectId"] == "p" else ["a", "b"]
            nodes = [dict(node=dict(id=i, name="backend" if i == "s" else i)) for i in ids]
            data = {"project": {"services": {"edges": nodes}}}
        elif op == "getServiceInfo":
            sid = args["serviceId"]
            project = dict(id="p", name="example") if sid == "s" else dict(id="q", name="other")
            data = {"service": dict(id=sid, name=sid, project=project)}
        elif op == "getMetrics":
            values = VALUES if args["environmentId"] == "e" else dict(CPU_USAGE=1, CPU_LIMIT=0)
            if not args.get("startDate") or not all(k in req["query"] for k in VALUES):
                self.send_error(400)
                return
            data = {"metrics": [dict(measurement=k, values=[dict(ts=1, value=99), dict(ts=2, value=v)])
                                for k, v in values.items()]}
        else:
            self.send_error(400)
            return
        self.send_response(200)
        self.end_headers()
        self.wfile.write(json.dumps(dict(data=data)).encode())


server = ThreadingHTTPServer(("", 443), Railway)
context = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
context.load_cert_chain("cert.pem", "key.pem")
server.socket = context.wrap_socket(server.socket, server_side=True)
server.serve_forever()
