package bot

import (
 "context"
 "net/http"
 "net/http/httptest"
 "testing"
)

func TestLookupUserProfile(t *testing.T){
 for _,tc:=range []struct{name,body string;terminal,found bool}{
  {"available",`{"ok":true,"result":{"id":42,"type":"private","first_name":"Test","username":"test_user"}}`,true,true},
  {"unavailable",`{"ok":false,"error_code":400}`,true,false},
  {"rate_limit",`{"ok":false,"error_code":429}`,false,false},
  {"wrong_id",`{"ok":true,"result":{"id":43,"type":"private"}}`,false,false},
  {"group",`{"ok":true,"result":{"id":42,"type":"group"}}`,false,false},
 }{
  t.Run(tc.name,func(t *testing.T){
   s:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){if r.Method!="POST"||r.FormValue("chat_id")!="42"{t.Error("wrong request")};_,_=w.Write([]byte(tc.body))}));defer s.Close()
   p,terminal:=lookupUserProfile(context.Background(),s.Client(),s.URL,42)
   if terminal!=tc.terminal||(p!=nil)!=tc.found{t.Fatal("unexpected lookup outcome")}
  })
 }
}
