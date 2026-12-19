package circuitbreaker

import (
	"fmt"
	"sync"

	"github.com/telark/telark/internal/api/logger"
	"github.com/telark/telark/services/discovery/internal/constants"
)

var (
	instance *Manager
	once     sync.Once

	restDependencies = []DependencyType{
		DependencyExporter, DependencyAuth,
	}
)

func GetManager() *Manager {
	once.Do(func() {
		instance = &Manager{
			breakers: make(map[DependencyType]*CircuitBreaker),
		}
		instance.initialize()
	})
	return instance
}

func (m *Manager) initialize() {
	m.breakers[DependencyRedis] = New(Config{
		Name:             string(DependencyRedis),
		FailureThreshold: constants.CircuitBreakerRedisFailureThreshold,
		SuccessThreshold: constants.CircuitBreakerDefaultSuccessThreshold,
		Timeout:          constants.CircuitBreakerRedisTimeout,
		OnStateChange:    m.createStateChangeHandler(DependencyRedis),
	})

	for _, dep := range restDependencies {
		m.breakers[dep] = New(Config{
			Name:             string(dep),
			FailureThreshold: constants.CircuitBreakerRestFailureThreshold,
			SuccessThreshold: constants.CircuitBreakerRestSuccessThreshold,
			Timeout:          constants.CircuitBreakerRestTimeout,
			OnStateChange:    m.createStateChangeHandler(dep),
		})
	}
}

func (*Manager) createStateChangeHandler(depType DependencyType) func(from, to State) {
	return func(from, to State) {
		logger := logger.GetLogger(constants.LoggerCircuitBreaker)

		switch to {
		case StateOpen:
			logger.Warn(fmt.Sprintf(
				string(constants.WarnCircuitBreakerOpen), string(depType),
			))
		case StateClosed:
			logger.Info(fmt.Sprintf(
				string(constants.InfoCircuitBreakerClosed), string(depType),
			))
		case StateHalfOpen:
			logger.Info(fmt.Sprintf(
				string(constants.InfoCircuitBreakerHalfOpen), string(depType),
			))
		default:
		}

		logger.Info(fmt.Sprintf(
			string(constants.InfoCircuitBreakerStateChange),
			string(depType), string(from), string(to),
		))
	}
}

func (m *Manager) Execute(depType DependencyType, operation func() error) error {
	m.mu.RLock()
	breaker, exists := m.breakers[depType]
	m.mu.RUnlock()

	if !exists {
		return fmt.Errorf(string(constants.ErrNoCircuitBreakerRegistered), string(depType))
	}

	return breaker.Execute(operation)
}

func (m *Manager) GetState(depType DependencyType) State {
	m.mu.RLock()
	breaker, exists := m.breakers[depType]
	m.mu.RUnlock()

	if !exists {
		return StateClosed
	}

	return breaker.GetState()
}

func (m *Manager) Reset(depType DependencyType) {
	m.mu.RLock()
	breaker, exists := m.breakers[depType]
	m.mu.RUnlock()

	if exists {
		breaker.Reset()
	}
}

func ExecuteRedis(operation func() error) error {
	return GetManager().Execute(DependencyRedis, operation)
}

func ExecuteExporter(operation func() error) error {
	return GetManager().Execute(DependencyExporter, operation)
}
