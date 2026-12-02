package initialize

import (
	"context"
	"time"

	"bokee/config"
	"bokee/global"
	"bokee/internal/mods/basic"
	"bokee/pkg/cryptox/hash"
	db "bokee/pkg/gormx"
	"bokee/pkg/randx"

	"go.uber.org/zap"
)

// initTimeout 初始化阶段的整体超时，避免数据库不可用时卡死启动流程
const initTimeout = 30 * time.Second

func initDb(cfg *config.Config) {
	if err := db.InitDB(cfg); err != nil {
		global.Log.Error("数据库初始化失败", zap.Error(err))
		panic("数据库初始化失败: " + err.Error())
	}

	ctx, cancel := context.WithTimeout(context.Background(), initTimeout)
	defer cancel()

	migrateTable(ctx)
	initRolesAndUser(ctx)
}

// migrateTable 迁移表结构
func migrateTable(ctx context.Context) {
	err := global.DB.WithContext(ctx).AutoMigrate(
		&basic.User{},
		&basic.Role{},
		&basic.Article{},
		&basic.Files{},
		&basic.UserAction{},
		&basic.Feedback{},
		&basic.FeedbackReply{},
		&basic.Conversation{},
		&basic.IMMessage{},
		&basic.ArticleComment{},
	)
	if err != nil {
		global.Log.Error("数据库表结构迁移失败", zap.Error(err))
		panic("数据库迁移失败: " + err.Error())
	}
	global.Log.Info("数据库表结构迁移完成")
}

// mustEnsureRole 按 code 幂等确保内置角色存在（不存在则创建），失败即中止启动
func mustEnsureRole(ctx context.Context, code uint, name string, sort int, remark string) basic.Role {
	role := basic.NewRole(name, code, sort, "normal", remark)
	if err := global.DB.WithContext(ctx).Where("code = ?", code).FirstOrCreate(role).Error; err != nil {
		global.Log.Error("初始化内置角色失败", zap.Uint("code", code), zap.String("name", name), zap.Error(err))
		panic("初始化内置角色失败: " + err.Error())
	}
	return *role
}

// initRolesAndUser 初始化内置角色与超级管理员：每次启动确保内置角色存在，用户表为空时创建超级管理员
func initRolesAndUser(ctx context.Context) {
	// 1. 内置角色：按 code 幂等创建
	adminRole := mustEnsureRole(ctx, uint(global.SuperRoleCode), "超级管理员", 1, "系统内置超级管理员角色")
	mustEnsureRole(ctx, uint(global.UserRoleCode), "普通用户", 2, "注册用户默认角色，拥有账户自助与个人文章管理权限")

	// 2. 用户表非空直接跳过
	var userCount int64
	if err := global.DB.WithContext(ctx).Model(&basic.User{}).Count(&userCount).Error; err != nil {
		global.Log.Error("检查用户表是否为空时出错，跳过超级管理员初始化", zap.Error(err))
		return
	}
	if userCount > 0 {
		global.Log.Info("用户表非空，跳过超级管理员初始化", zap.Int64("userCount", userCount))
		return
	}

	// 3. 首次启动：创建超级管理员
	pwd := global.Config.System.DefaultAdminPassword
	generated := pwd == ""
	if generated {
		pwd = randx.RandomDigitCode(10)
	}

	hashed, err := hash.GeneratePassword(pwd)
	if err != nil {
		global.Log.Error("初始化超级管理员失败：密码加密异常", zap.Error(err))
		panic("密码加密失败: " + err.Error())
	}

	newUser := basic.NewUser("superAdmin", hashed, "", "", "", "")
	newUser.Roles = []basic.Role{adminRole}
	if err := global.DB.WithContext(ctx).Create(newUser).Error; err != nil {
		global.Log.Error("初始化超级管理员失败", zap.Error(err))
		panic("初始化超级管理员失败: " + err.Error())
	}

	global.Log.Info("初始化完成：已创建超级管理员账户并关联超级管理员角色", zap.String("username", newUser.Name))
	if generated {
		global.Log.Info("未配置 default-admin-password，已自动生成随机密码，请登录后立即修改", zap.String("password", pwd))
	}
}
