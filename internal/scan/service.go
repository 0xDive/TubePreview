package scan

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/0xDive/TubePreview/internal/domain"
	"github.com/0xDive/TubePreview/internal/images"
	"github.com/0xDive/TubePreview/internal/store"
	"github.com/0xDive/TubePreview/internal/youtube"
)

var ErrBusy=errors.New("another scan is running")
var ErrNotFound=errors.New("scan not found")

type Config struct{ Experimental bool; APIKey string }
type Service struct {
	mu sync.Mutex
	db *store.Store
	client *youtube.Client
	cfg Config
	active *job
	wg sync.WaitGroup
	closed bool
}
type job struct{ value domain.Scan; cancel context.CancelFunc }

func New(db *store.Store,cfg Config)*Service{return &Service{db:db,client:youtube.NewClient(),cfg:cfg}}

func (s *Service) Start(req domain.Request)(domain.Scan,error){
	id,err:=youtube.ParseVideoID(req.Input);if err!=nil{return domain.Scan{},err}
	if req.Mode==""{req.Mode=domain.Deep}
	if req.Mode!=domain.Quick && req.Mode!=domain.Deep{return domain.Scan{},errors.New("mode must be quick or deep")}
	locales,err:=youtube.ValidateLocales(req.Locales);if err!=nil{return domain.Scan{},err}
	var raw [16]byte;if _,err=rand.Read(raw[:]);err!=nil{return domain.Scan{},err}
	budget:=40;if req.Mode==domain.Deep{budget=250}
	now:=time.Now().UTC()
	value:=domain.Scan{ID:hex.EncodeToString(raw[:]),VideoID:id,Mode:req.Mode,State:domain.Queued,CreatedAt:now,UpdatedAt:now,Budget:budget,Probes:[]domain.Probe{},Metadata:[]domain.Metadata{},Warnings:[]string{}}
	s.mu.Lock()
	if s.closed || s.active!=nil{s.mu.Unlock();return domain.Scan{},ErrBusy}
	ctx,cancel:=context.WithTimeout(context.Background(),12*time.Minute)
	j:=&job{value:value,cancel:cancel}
	s.active=j;s.wg.Add(1);s.mu.Unlock()
	go s.run(ctx,j,locales)
	return value,nil
}

func clone(v domain.Scan) domain.Scan{
	// A snapshot is independent of append operations by the worker.
	b,_:=json.Marshal(v);var copy domain.Scan;_ = json.Unmarshal(b,&copy);return copy
}

func (s *Service) update(j *job,f func(*domain.Scan)){s.mu.Lock();defer s.mu.Unlock();f(&j.value);j.value.UpdatedAt=time.Now().UTC()}
func (s *Service) Get(ctx context.Context,id string)(domain.Scan,error){
	s.mu.Lock()
	if s.active!=nil && s.active.value.ID==id{v:=clone(s.active.value);s.mu.Unlock();return v,nil}
	s.mu.Unlock()
	v,err:=s.db.Get(ctx,id);if errors.Is(err,sql.ErrNoRows){return v,ErrNotFound};return v,err
}

func (s *Service) List(ctx context.Context)([]domain.Scan,error){
	out,err:=s.db.List(ctx);if err!=nil{return nil,err}
	s.mu.Lock();defer s.mu.Unlock()
	if s.active!=nil{
		v:=clone(s.active.value)
		for _,x:=range out{if x.ID==v.ID{return out,nil}}
		out=append([]domain.Scan{v},out...)
	}
	return out,nil
}

func (s *Service) Cancel(id string)error{
	s.mu.Lock();defer s.mu.Unlock()
	if s.active==nil || s.active.value.ID!=id{return ErrNotFound};s.active.cancel();return nil
}

func(s *Service) Close(){s.mu.Lock();s.closed=true;if s.active!=nil{s.active.cancel()};s.mu.Unlock();s.wg.Wait()}

func (s *Service) run(ctx context.Context,j *job,locales []string){
	defer s.wg.Done()
	defer j.cancel()
	s.update(j,func(v *domain.Scan){v.State=domain.Running})
	id,deep,budget:=j.value.VideoID,j.value.Mode==domain.Deep,j.value.Budget
	if len(locales)==0{locales=youtube.Locales();if !deep{locales=locales[:8]}}
	if !s.cfg.Experimental{s.update(j,func(v *domain.Scan){v.Warnings=append(v.Warnings,"Experimental locale, variant and watch-page providers are disabled by server configuration.")})}
	if s.cfg.APIKey=="" && !s.cfg.Experimental{s.update(j,func(v *domain.Scan){v.Warnings=append(v.Warnings,"Metadata unavailable: configure an API key or enable permitted experimental sources.")})}
	seen:=map[string]bool{}
	attempted,assets:=0,0
	limited:=false
	addProbe:=func(p domain.Probe){attempted++;s.update(j,func(v *domain.Scan){v.Probes=append(v.Probes,p);v.Attempted=attempted;if v.Planned<attempted{v.Planned=attempted}})}
	canRun:=func()bool{if ctx.Err()!=nil{return false};if attempted>=budget{limited=true;return false};return true}
	// Mark 403/429 as upstream refusal, not evidence that an asset does not exist.
	outcome:=func(status int,err error)string{
		if err==nil{return "ok"}
		if status==404||status==410{return "not_found"}
		if status==403||status==429{return "blocked"}
		return "error"
	}
	probeImage:=func(c youtube.Candidate){
		if !canRun()||!youtube.ValidThumbnail(c.URL,id){return}
		key:=c.Provider+"\x00"+c.Locale+"\x00"+c.Region+"\x00"+c.URL
		if seen[key]{return};seen[key]=true
		p:=youtube.Describe(c);start:=time.Now()
		body,status,err:=s.client.Get(ctx,c.URL,c.Locale)
		p.HTTPStatus=status;p.Outcome=outcome(status,err)
		if err!=nil{p.Note=err.Error()}else{
			a,e:=images.Inspect(body)
			if e!=nil{p.Outcome="invalid_image";p.Note=e.Error()}else if e=s.db.PutAsset(a,body);e!=nil{p.Outcome="error";p.Note="asset persistence failed"}else{
				p.Asset=&a;assets++
				// Small fallback images are surfaced, not silently counted as high-resolution assets.
				if a.Width<=120 && (p.Kind=="localized" || p.Kind=="custom_variant"){p.Note="small response; may be a fallback"}
			}
		}
		p.ElapsedMS=time.Since(start).Milliseconds();addProbe(p)
	}
	probeMeta:=func(provider,raw,display,locale string,parse func([]byte)([]domain.Metadata,[]youtube.Candidate,error)){
		if !canRun(){return}
		p:=domain.Probe{Provider:provider,URL:display,RequestedLocale:locale}
		start:=time.Now();body,status,err:=s.client.Get(ctx,raw,locale)
		p.HTTPStatus=status;p.Outcome=outcome(status,err)
		var candidates []youtube.Candidate
		if err==nil{
			var meta []domain.Metadata
			meta,candidates,err=parse(body)
			if err==nil{s.update(j,func(v *domain.Scan){v.Metadata=append(v.Metadata,meta...)})}else{p.Outcome="unavailable"}
		}
		if err!=nil{p.Note=err.Error()}
		p.ElapsedMS=time.Since(start).Milliseconds();addProbe(p)
		for _,c:=range candidates{probeImage(c)}
	}
	base:=youtube.Standard(id,deep)
	var variants,localized []youtube.Candidate
	var contexts []string
	if s.cfg.Experimental{
		variants=youtube.Variants(id,deep);localized=youtube.Localized(id,locales,deep)
		contexts=locales
		// Prioritize one observed response per language, without an unbounded region cross-product.
		if len(contexts)>12{contexts=contexts[:12]}
	}
	planned:=len(base)+len(variants)+len(localized)+len(contexts)
	if s.cfg.Experimental{planned++}
	if s.cfg.APIKey!=""{planned++}
	s.update(j,func(v *domain.Scan){v.Planned=planned})
	for _,c:=range base{probeImage(c)}
	if s.cfg.APIKey!=""{
		raw:=youtube.DataURL(id,s.cfg.APIKey)
		probeMeta("data-api",raw,youtube.DataURL(id,"REDACTED"),"",func(b []byte)([]domain.Metadata,[]youtube.Candidate,error){
			m,c,e:=youtube.ParseData(b,id);return []domain.Metadata{m},c,e
		})
	}
	for _,c:=range variants{probeImage(c)}
	for _,locale:=range contexts{
		raw:=youtube.WatchURL(id,locale,"")
		probeMeta("watch-page",raw,raw,locale,func(b []byte)([]domain.Metadata,[]youtube.Candidate,error){
			m,c,e:=youtube.ParseWatch(b,id,locale,"");return []domain.Metadata{m},c,e
		})
	}
	if s.cfg.Experimental{
		raw:=youtube.SearchURL(id,"en")
		probeMeta("search-card",raw,raw,"en",func(b []byte)([]domain.Metadata,[]youtube.Candidate,error){return youtube.ParseSearch(b,id,"en")})
	}
	for _,c:=range localized{probeImage(c)}
	s.update(j,func(v *domain.Scan){
		switch{case errors.Is(ctx.Err(),context.Canceled):v.State=domain.Canceled
		case ctx.Err()!=nil:v.State=domain.Partial;v.Warnings=append(v.Warnings,"Scan deadline reached.")
		case assets==0&&len(v.Metadata)==0:v.State=domain.Failed
		case limited:v.State=domain.Partial;v.Warnings=append(v.Warnings,"Request budget reached; remaining candidates were not checked.")
		default:v.State=domain.Completed
		}
		if v.State==domain.Completed{
			for _,p:=range v.Probes{if p.Outcome=="blocked"||p.Outcome=="error"||p.Outcome=="unavailable"||p.Outcome=="invalid_image"{v.State=domain.Partial;break}}
		}
		v.Warnings=append(v.Warnings,"Coverage is observational; missing URLs do not prove that no alternative exists.")
	})
	s.mu.Lock();finished:=clone(j.value);s.mu.Unlock()
	persistCtx,cancel:=context.WithTimeout(context.Background(),5*time.Second);defer cancel()
	if err:=s.db.Save(persistCtx,finished);err!=nil{
		slog.Error("persist scan","scan",finished.ID,"error",err)
		// Keep the terminal result accessible in memory until a restart.
		s.update(j,func(v *domain.Scan){v.State=domain.Partial;v.Warnings=append(v.Warnings,"Scan history could not be saved.")})
		return
	}
	s.mu.Lock();s.active=nil;s.mu.Unlock()
}
