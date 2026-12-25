// Code generated - DO NOT EDIT.
// This file is a generated binding and any manual changes will be lost.

package vault

import (
	"context"
	"errors"
	"math/big"
	"strings"
	"time"

	ethereum "github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/accounts/abi/bind"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/event"
)

// Reference imports to suppress errors if they are not otherwise used.
var (
	_ = errors.New
	_ = big.NewInt
	_ = strings.NewReader
	_ = ethereum.NotFound
	_ = bind.Bind
	_ = common.Big1
	_ = types.BloomLookup
	_ = event.NewSubscription
	_ = abi.ConvertType
	_ = time.Tick
	_ = context.Background
)

// VaultMetaData contains all meta data concerning the Vault contract.
var VaultMetaData = &bind.MetaData{
	ABI: "[{\"type\":\"constructor\",\"inputs\":[],\"stateMutability\":\"nonpayable\"},{\"type\":\"fallback\",\"stateMutability\":\"payable\"},{\"type\":\"receive\",\"stateMutability\":\"payable\"},{\"type\":\"function\",\"name\":\"WITHDRAW_TYPEHASH\",\"inputs\":[],\"outputs\":[{\"name\":\"\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"addToken\",\"inputs\":[{\"name\":\"token\",\"type\":\"address\",\"internalType\":\"address\"}],\"outputs\":[],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"applyForceWithdraw\",\"inputs\":[],\"outputs\":[],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"deposit\",\"inputs\":[{\"name\":\"token\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"amount\",\"type\":\"uint256\",\"internalType\":\"uint256\"}],\"outputs\":[],\"stateMutability\":\"payable\"},{\"type\":\"function\",\"name\":\"eip712Domain\",\"inputs\":[],\"outputs\":[{\"name\":\"fields\",\"type\":\"bytes1\",\"internalType\":\"bytes1\"},{\"name\":\"name\",\"type\":\"string\",\"internalType\":\"string\"},{\"name\":\"version\",\"type\":\"string\",\"internalType\":\"string\"},{\"name\":\"chainId\",\"type\":\"uint256\",\"internalType\":\"uint256\"},{\"name\":\"verifyingContract\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"salt\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"},{\"name\":\"extensions\",\"type\":\"uint256[]\",\"internalType\":\"uint256[]\"}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"forceWithdraw\",\"inputs\":[],\"outputs\":[],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"getAllTokens\",\"inputs\":[],\"outputs\":[{\"name\":\"\",\"type\":\"address[]\",\"internalType\":\"address[]\"}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"getTokenBalance\",\"inputs\":[{\"name\":\"user\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"token\",\"type\":\"address\",\"internalType\":\"address\"}],\"outputs\":[{\"name\":\"\",\"type\":\"uint256\",\"internalType\":\"uint256\"}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"isWithdrawIdUsed\",\"inputs\":[{\"name\":\"user\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"withdrawId\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"}],\"outputs\":[{\"name\":\"\",\"type\":\"bool\",\"internalType\":\"bool\"}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"owner\",\"inputs\":[],\"outputs\":[{\"name\":\"\",\"type\":\"address\",\"internalType\":\"address\"}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"renounceOwnership\",\"inputs\":[],\"outputs\":[],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"settleContractAddr\",\"inputs\":[],\"outputs\":[{\"name\":\"\",\"type\":\"address\",\"internalType\":\"address\"}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"settleTransfer\",\"inputs\":[{\"name\":\"token\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"from\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"to\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"amount\",\"type\":\"uint256\",\"internalType\":\"uint256\"},{\"name\":\"settleId\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"},{\"name\":\"tradeId\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"}],\"outputs\":[],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"tokenCount\",\"inputs\":[],\"outputs\":[{\"name\":\"\",\"type\":\"uint256\",\"internalType\":\"uint256\"}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"transferOwnership\",\"inputs\":[{\"name\":\"newOwner\",\"type\":\"address\",\"internalType\":\"address\"}],\"outputs\":[],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"updateSettleContractAddr\",\"inputs\":[{\"name\":\"newAddr\",\"type\":\"address\",\"internalType\":\"address\"}],\"outputs\":[],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"withdrawByAdmin\",\"inputs\":[{\"name\":\"user\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"token\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"amount\",\"type\":\"uint256\",\"internalType\":\"uint256\"},{\"name\":\"withdrawId\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"},{\"name\":\"expireAt\",\"type\":\"uint256\",\"internalType\":\"uint256\"},{\"name\":\"sig\",\"type\":\"bytes\",\"internalType\":\"bytes\"}],\"outputs\":[],\"stateMutability\":\"nonpayable\"},{\"type\":\"event\",\"name\":\"AddTokenEvent\",\"inputs\":[{\"name\":\"token\",\"type\":\"address\",\"indexed\":true,\"internalType\":\"address\"}],\"anonymous\":false},{\"type\":\"event\",\"name\":\"ApplyForceWithdrawEvent\",\"inputs\":[{\"name\":\"user\",\"type\":\"address\",\"indexed\":true,\"internalType\":\"address\"}],\"anonymous\":false},{\"type\":\"event\",\"name\":\"DepositEvent\",\"inputs\":[{\"name\":\"user\",\"type\":\"address\",\"indexed\":true,\"internalType\":\"address\"},{\"name\":\"token\",\"type\":\"address\",\"indexed\":true,\"internalType\":\"address\"},{\"name\":\"amount\",\"type\":\"uint256\",\"indexed\":false,\"internalType\":\"uint256\"}],\"anonymous\":false},{\"type\":\"event\",\"name\":\"EIP712DomainChanged\",\"inputs\":[],\"anonymous\":false},{\"type\":\"event\",\"name\":\"ForceWithdrawEvent\",\"inputs\":[{\"name\":\"user\",\"type\":\"address\",\"indexed\":true,\"internalType\":\"address\"}],\"anonymous\":false},{\"type\":\"event\",\"name\":\"OwnershipTransferred\",\"inputs\":[{\"name\":\"previousOwner\",\"type\":\"address\",\"indexed\":true,\"internalType\":\"address\"},{\"name\":\"newOwner\",\"type\":\"address\",\"indexed\":true,\"internalType\":\"address\"}],\"anonymous\":false},{\"type\":\"event\",\"name\":\"SettleContractAddrUpdateEvent\",\"inputs\":[{\"name\":\"newAddr\",\"type\":\"address\",\"indexed\":true,\"internalType\":\"address\"},{\"name\":\"oldAddr\",\"type\":\"address\",\"indexed\":true,\"internalType\":\"address\"}],\"anonymous\":false},{\"type\":\"event\",\"name\":\"SettleTransferEvent\",\"inputs\":[{\"name\":\"from\",\"type\":\"address\",\"indexed\":true,\"internalType\":\"address\"},{\"name\":\"to\",\"type\":\"address\",\"indexed\":true,\"internalType\":\"address\"},{\"name\":\"token\",\"type\":\"address\",\"indexed\":true,\"internalType\":\"address\"},{\"name\":\"amount\",\"type\":\"uint256\",\"indexed\":false,\"internalType\":\"uint256\"},{\"name\":\"settleId\",\"type\":\"bytes32\",\"indexed\":false,\"internalType\":\"bytes32\"},{\"name\":\"tradeId\",\"type\":\"bytes32\",\"indexed\":false,\"internalType\":\"bytes32\"}],\"anonymous\":false},{\"type\":\"event\",\"name\":\"WithdrawByAdminEvent\",\"inputs\":[{\"name\":\"user\",\"type\":\"address\",\"indexed\":true,\"internalType\":\"address\"},{\"name\":\"token\",\"type\":\"address\",\"indexed\":true,\"internalType\":\"address\"},{\"name\":\"amount\",\"type\":\"uint256\",\"indexed\":false,\"internalType\":\"uint256\"},{\"name\":\"withdrawId\",\"type\":\"bytes32\",\"indexed\":true,\"internalType\":\"bytes32\"}],\"anonymous\":false},{\"type\":\"error\",\"name\":\"DuplicatedForceWithdrawApply\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"DuplicatedWithdrawId\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"ECDSAInvalidSignature\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"ECDSAInvalidSignatureLength\",\"inputs\":[{\"name\":\"length\",\"type\":\"uint256\",\"internalType\":\"uint256\"}]},{\"type\":\"error\",\"name\":\"ECDSAInvalidSignatureS\",\"inputs\":[{\"name\":\"s\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"}]},{\"type\":\"error\",\"name\":\"ExpiredWithdraw\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"InsufficientBalance\",\"inputs\":[{\"name\":\"token\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"amount\",\"type\":\"uint256\",\"internalType\":\"uint256\"},{\"name\":\"balance\",\"type\":\"uint256\",\"internalType\":\"uint256\"}]},{\"type\":\"error\",\"name\":\"InvalidShortString\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"InvalidWithdrawSignature\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"NotAppliedForceWithdraw\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"NotReachAllowForceWithdrawTime\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"NotSupportedToken\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"OwnableInvalidOwner\",\"inputs\":[{\"name\":\"owner\",\"type\":\"address\",\"internalType\":\"address\"}]},{\"type\":\"error\",\"name\":\"OwnableUnauthorizedAccount\",\"inputs\":[{\"name\":\"account\",\"type\":\"address\",\"internalType\":\"address\"}]},{\"type\":\"error\",\"name\":\"ReentrancyGuardReentrantCall\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"SafeERC20FailedOperation\",\"inputs\":[{\"name\":\"token\",\"type\":\"address\",\"internalType\":\"address\"}]},{\"type\":\"error\",\"name\":\"SettleInsufficientBalance\",\"inputs\":[{\"name\":\"tradeId\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"},{\"name\":\"from\",\"type\":\"address\",\"internalType\":\"address\"}]},{\"type\":\"error\",\"name\":\"StringTooLong\",\"inputs\":[{\"name\":\"str\",\"type\":\"string\",\"internalType\":\"string\"}]},{\"type\":\"error\",\"name\":\"TransferETHError\",\"inputs\":[]}]",
}

// VaultABI is the input ABI used to generate the binding from.
// Deprecated: Use VaultMetaData.ABI instead.
var VaultABI = VaultMetaData.ABI

// Vault is an auto generated Go binding around an Ethereum contract.
type Vault struct {
	VaultCaller     // Read-only binding to the contract
	VaultTransactor // Write-only binding to the contract
	VaultFilterer   // Log filterer for contract events
}

// VaultCaller is an auto generated read-only Go binding around an Ethereum contract.
type VaultCaller struct {
	contract *bind.BoundContract // Generic contract wrapper for the low level calls
}

// VaultTransactor is an auto generated write-only Go binding around an Ethereum contract.
type VaultTransactor struct {
	contract *bind.BoundContract // Generic contract wrapper for the low level calls
}

// VaultFilterer is an auto generated log filtering Go binding around an Ethereum contract events.
type VaultFilterer struct {
	contract *bind.BoundContract // Generic contract wrapper for the low level calls
}

// VaultSession is an auto generated Go binding around an Ethereum contract,
// with pre-set call and transact options.
type VaultSession struct {
	Contract     *Vault            // Generic contract binding to set the session for
	CallOpts     bind.CallOpts     // Call options to use throughout this session
	TransactOpts bind.TransactOpts // Transaction auth options to use throughout this session
}

// VaultCallerSession is an auto generated read-only Go binding around an Ethereum contract,
// with pre-set call options.
type VaultCallerSession struct {
	Contract *VaultCaller  // Generic contract caller binding to set the session for
	CallOpts bind.CallOpts // Call options to use throughout this session
}

// VaultTransactorSession is an auto generated write-only Go binding around an Ethereum contract,
// with pre-set transact options.
type VaultTransactorSession struct {
	Contract     *VaultTransactor  // Generic contract transactor binding to set the session for
	TransactOpts bind.TransactOpts // Transaction auth options to use throughout this session
}

// VaultRaw is an auto generated low-level Go binding around an Ethereum contract.
type VaultRaw struct {
	Contract *Vault // Generic contract binding to access the raw methods on
}

// VaultCallerRaw is an auto generated low-level read-only Go binding around an Ethereum contract.
type VaultCallerRaw struct {
	Contract *VaultCaller // Generic read-only contract binding to access the raw methods on
}

// VaultTransactorRaw is an auto generated low-level write-only Go binding around an Ethereum contract.
type VaultTransactorRaw struct {
	Contract *VaultTransactor // Generic write-only contract binding to access the raw methods on
}

// NewVault creates a new instance of Vault, bound to a specific deployed contract.
func NewVault(address common.Address, backend bind.ContractBackend) (*Vault, error) {
	contract, err := bindVault(address, backend, backend, backend)
	if err != nil {
		return nil, err
	}
	return &Vault{VaultCaller: VaultCaller{contract: contract}, VaultTransactor: VaultTransactor{contract: contract}, VaultFilterer: VaultFilterer{contract: contract}}, nil
}

// NewVaultCaller creates a new read-only instance of Vault, bound to a specific deployed contract.
func NewVaultCaller(address common.Address, caller bind.ContractCaller) (*VaultCaller, error) {
	contract, err := bindVault(address, caller, nil, nil)
	if err != nil {
		return nil, err
	}
	return &VaultCaller{contract: contract}, nil
}

// NewVaultTransactor creates a new write-only instance of Vault, bound to a specific deployed contract.
func NewVaultTransactor(address common.Address, transactor bind.ContractTransactor) (*VaultTransactor, error) {
	contract, err := bindVault(address, nil, transactor, nil)
	if err != nil {
		return nil, err
	}
	return &VaultTransactor{contract: contract}, nil
}

// NewVaultFilterer creates a new log filterer instance of Vault, bound to a specific deployed contract.
func NewVaultFilterer(address common.Address, filterer bind.ContractFilterer) (*VaultFilterer, error) {
	contract, err := bindVault(address, nil, nil, filterer)
	if err != nil {
		return nil, err
	}
	return &VaultFilterer{contract: contract}, nil
}

// bindVault binds a generic wrapper to an already deployed contract.
func bindVault(address common.Address, caller bind.ContractCaller, transactor bind.ContractTransactor, filterer bind.ContractFilterer) (*bind.BoundContract, error) {
	parsed, err := VaultMetaData.GetAbi()
	if err != nil {
		return nil, err
	}
	return bind.NewBoundContract(address, *parsed, caller, transactor, filterer), nil
}

// Call invokes the (constant) contract method with params as input values and
// sets the output to result. The result type might be a single field for simple
// returns, a slice of interfaces for anonymous returns and a struct for named
// returns.
func (_Vault *VaultRaw) Call(opts *bind.CallOpts, result *[]interface{}, method string, params ...interface{}) error {
	return _Vault.Contract.VaultCaller.contract.Call(opts, result, method, params...)
}

// Transfer initiates a plain transaction to move funds to the contract, calling
// its default method if one is available.
func (_Vault *VaultRaw) Transfer(opts *bind.TransactOpts) (*types.Transaction, error) {
	return _Vault.Contract.VaultTransactor.contract.Transfer(opts)
}

// Transact invokes the (paid) contract method with params as input values.
func (_Vault *VaultRaw) Transact(opts *bind.TransactOpts, method string, params ...interface{}) (*types.Transaction, error) {
	return _Vault.Contract.VaultTransactor.contract.Transact(opts, method, params...)
}

// Call invokes the (constant) contract method with params as input values and
// sets the output to result. The result type might be a single field for simple
// returns, a slice of interfaces for anonymous returns and a struct for named
// returns.
func (_Vault *VaultCallerRaw) Call(opts *bind.CallOpts, result *[]interface{}, method string, params ...interface{}) error {
	return _Vault.Contract.contract.Call(opts, result, method, params...)
}

// Transfer initiates a plain transaction to move funds to the contract, calling
// its default method if one is available.
func (_Vault *VaultTransactorRaw) Transfer(opts *bind.TransactOpts) (*types.Transaction, error) {
	return _Vault.Contract.contract.Transfer(opts)
}

// Transact invokes the (paid) contract method with params as input values.
func (_Vault *VaultTransactorRaw) Transact(opts *bind.TransactOpts, method string, params ...interface{}) (*types.Transaction, error) {
	return _Vault.Contract.contract.Transact(opts, method, params...)
}

// WITHDRAWTYPEHASH is a free data retrieval call binding the contract method 0x76c5d758.
//
// Solidity: function WITHDRAW_TYPEHASH() view returns(bytes32)
func (_Vault *VaultCaller) WITHDRAWTYPEHASH(opts *bind.CallOpts) ([32]byte, error) {
	var out []interface{}
	err := _Vault.contract.Call(opts, &out, "WITHDRAW_TYPEHASH")

	if err != nil {
		return *new([32]byte), err
	}

	out0 := *abi.ConvertType(out[0], new([32]byte)).(*[32]byte)

	return out0, err

}

// WITHDRAWTYPEHASH is a free data retrieval call binding the contract method 0x76c5d758.
//
// Solidity: function WITHDRAW_TYPEHASH() view returns(bytes32)
func (_Vault *VaultSession) WITHDRAWTYPEHASH() ([32]byte, error) {
	return _Vault.Contract.WITHDRAWTYPEHASH(&_Vault.CallOpts)
}

// WITHDRAWTYPEHASH is a free data retrieval call binding the contract method 0x76c5d758.
//
// Solidity: function WITHDRAW_TYPEHASH() view returns(bytes32)
func (_Vault *VaultCallerSession) WITHDRAWTYPEHASH() ([32]byte, error) {
	return _Vault.Contract.WITHDRAWTYPEHASH(&_Vault.CallOpts)
}

// Eip712Domain is a free data retrieval call binding the contract method 0x84b0196e.
//
// Solidity: function eip712Domain() view returns(bytes1 fields, string name, string version, uint256 chainId, address verifyingContract, bytes32 salt, uint256[] extensions)
func (_Vault *VaultCaller) Eip712Domain(opts *bind.CallOpts) (struct {
	Fields            [1]byte
	Name              string
	Version           string
	ChainId           *big.Int
	VerifyingContract common.Address
	Salt              [32]byte
	Extensions        []*big.Int
}, error) {
	var out []interface{}
	err := _Vault.contract.Call(opts, &out, "eip712Domain")

	outstruct := new(struct {
		Fields            [1]byte
		Name              string
		Version           string
		ChainId           *big.Int
		VerifyingContract common.Address
		Salt              [32]byte
		Extensions        []*big.Int
	})
	if err != nil {
		return *outstruct, err
	}

	outstruct.Fields = *abi.ConvertType(out[0], new([1]byte)).(*[1]byte)
	outstruct.Name = *abi.ConvertType(out[1], new(string)).(*string)
	outstruct.Version = *abi.ConvertType(out[2], new(string)).(*string)
	outstruct.ChainId = *abi.ConvertType(out[3], new(*big.Int)).(**big.Int)
	outstruct.VerifyingContract = *abi.ConvertType(out[4], new(common.Address)).(*common.Address)
	outstruct.Salt = *abi.ConvertType(out[5], new([32]byte)).(*[32]byte)
	outstruct.Extensions = *abi.ConvertType(out[6], new([]*big.Int)).(*[]*big.Int)

	return *outstruct, err

}

// Eip712Domain is a free data retrieval call binding the contract method 0x84b0196e.
//
// Solidity: function eip712Domain() view returns(bytes1 fields, string name, string version, uint256 chainId, address verifyingContract, bytes32 salt, uint256[] extensions)
func (_Vault *VaultSession) Eip712Domain() (struct {
	Fields            [1]byte
	Name              string
	Version           string
	ChainId           *big.Int
	VerifyingContract common.Address
	Salt              [32]byte
	Extensions        []*big.Int
}, error) {
	return _Vault.Contract.Eip712Domain(&_Vault.CallOpts)
}

// Eip712Domain is a free data retrieval call binding the contract method 0x84b0196e.
//
// Solidity: function eip712Domain() view returns(bytes1 fields, string name, string version, uint256 chainId, address verifyingContract, bytes32 salt, uint256[] extensions)
func (_Vault *VaultCallerSession) Eip712Domain() (struct {
	Fields            [1]byte
	Name              string
	Version           string
	ChainId           *big.Int
	VerifyingContract common.Address
	Salt              [32]byte
	Extensions        []*big.Int
}, error) {
	return _Vault.Contract.Eip712Domain(&_Vault.CallOpts)
}

// GetAllTokens is a free data retrieval call binding the contract method 0x2a5c792a.
//
// Solidity: function getAllTokens() view returns(address[])
func (_Vault *VaultCaller) GetAllTokens(opts *bind.CallOpts) ([]common.Address, error) {
	var out []interface{}
	err := _Vault.contract.Call(opts, &out, "getAllTokens")

	if err != nil {
		return *new([]common.Address), err
	}

	out0 := *abi.ConvertType(out[0], new([]common.Address)).(*[]common.Address)

	return out0, err

}

// GetAllTokens is a free data retrieval call binding the contract method 0x2a5c792a.
//
// Solidity: function getAllTokens() view returns(address[])
func (_Vault *VaultSession) GetAllTokens() ([]common.Address, error) {
	return _Vault.Contract.GetAllTokens(&_Vault.CallOpts)
}

// GetAllTokens is a free data retrieval call binding the contract method 0x2a5c792a.
//
// Solidity: function getAllTokens() view returns(address[])
func (_Vault *VaultCallerSession) GetAllTokens() ([]common.Address, error) {
	return _Vault.Contract.GetAllTokens(&_Vault.CallOpts)
}

// GetTokenBalance is a free data retrieval call binding the contract method 0xc489744b.
//
// Solidity: function getTokenBalance(address user, address token) view returns(uint256)
func (_Vault *VaultCaller) GetTokenBalance(opts *bind.CallOpts, user common.Address, token common.Address) (*big.Int, error) {
	var out []interface{}
	err := _Vault.contract.Call(opts, &out, "getTokenBalance", user, token)

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// GetTokenBalance is a free data retrieval call binding the contract method 0xc489744b.
//
// Solidity: function getTokenBalance(address user, address token) view returns(uint256)
func (_Vault *VaultSession) GetTokenBalance(user common.Address, token common.Address) (*big.Int, error) {
	return _Vault.Contract.GetTokenBalance(&_Vault.CallOpts, user, token)
}

// GetTokenBalance is a free data retrieval call binding the contract method 0xc489744b.
//
// Solidity: function getTokenBalance(address user, address token) view returns(uint256)
func (_Vault *VaultCallerSession) GetTokenBalance(user common.Address, token common.Address) (*big.Int, error) {
	return _Vault.Contract.GetTokenBalance(&_Vault.CallOpts, user, token)
}

// IsWithdrawIdUsed is a free data retrieval call binding the contract method 0xc2b12421.
//
// Solidity: function isWithdrawIdUsed(address user, bytes32 withdrawId) view returns(bool)
func (_Vault *VaultCaller) IsWithdrawIdUsed(opts *bind.CallOpts, user common.Address, withdrawId [32]byte) (bool, error) {
	var out []interface{}
	err := _Vault.contract.Call(opts, &out, "isWithdrawIdUsed", user, withdrawId)

	if err != nil {
		return *new(bool), err
	}

	out0 := *abi.ConvertType(out[0], new(bool)).(*bool)

	return out0, err

}

// IsWithdrawIdUsed is a free data retrieval call binding the contract method 0xc2b12421.
//
// Solidity: function isWithdrawIdUsed(address user, bytes32 withdrawId) view returns(bool)
func (_Vault *VaultSession) IsWithdrawIdUsed(user common.Address, withdrawId [32]byte) (bool, error) {
	return _Vault.Contract.IsWithdrawIdUsed(&_Vault.CallOpts, user, withdrawId)
}

// IsWithdrawIdUsed is a free data retrieval call binding the contract method 0xc2b12421.
//
// Solidity: function isWithdrawIdUsed(address user, bytes32 withdrawId) view returns(bool)
func (_Vault *VaultCallerSession) IsWithdrawIdUsed(user common.Address, withdrawId [32]byte) (bool, error) {
	return _Vault.Contract.IsWithdrawIdUsed(&_Vault.CallOpts, user, withdrawId)
}

// Owner is a free data retrieval call binding the contract method 0x8da5cb5b.
//
// Solidity: function owner() view returns(address)
func (_Vault *VaultCaller) Owner(opts *bind.CallOpts) (common.Address, error) {
	var out []interface{}
	err := _Vault.contract.Call(opts, &out, "owner")

	if err != nil {
		return *new(common.Address), err
	}

	out0 := *abi.ConvertType(out[0], new(common.Address)).(*common.Address)

	return out0, err

}

// Owner is a free data retrieval call binding the contract method 0x8da5cb5b.
//
// Solidity: function owner() view returns(address)
func (_Vault *VaultSession) Owner() (common.Address, error) {
	return _Vault.Contract.Owner(&_Vault.CallOpts)
}

// Owner is a free data retrieval call binding the contract method 0x8da5cb5b.
//
// Solidity: function owner() view returns(address)
func (_Vault *VaultCallerSession) Owner() (common.Address, error) {
	return _Vault.Contract.Owner(&_Vault.CallOpts)
}

// SettleContractAddr is a free data retrieval call binding the contract method 0x695c599a.
//
// Solidity: function settleContractAddr() view returns(address)
func (_Vault *VaultCaller) SettleContractAddr(opts *bind.CallOpts) (common.Address, error) {
	var out []interface{}
	err := _Vault.contract.Call(opts, &out, "settleContractAddr")

	if err != nil {
		return *new(common.Address), err
	}

	out0 := *abi.ConvertType(out[0], new(common.Address)).(*common.Address)

	return out0, err

}

// SettleContractAddr is a free data retrieval call binding the contract method 0x695c599a.
//
// Solidity: function settleContractAddr() view returns(address)
func (_Vault *VaultSession) SettleContractAddr() (common.Address, error) {
	return _Vault.Contract.SettleContractAddr(&_Vault.CallOpts)
}

// SettleContractAddr is a free data retrieval call binding the contract method 0x695c599a.
//
// Solidity: function settleContractAddr() view returns(address)
func (_Vault *VaultCallerSession) SettleContractAddr() (common.Address, error) {
	return _Vault.Contract.SettleContractAddr(&_Vault.CallOpts)
}

// TokenCount is a free data retrieval call binding the contract method 0x9f181b5e.
//
// Solidity: function tokenCount() view returns(uint256)
func (_Vault *VaultCaller) TokenCount(opts *bind.CallOpts) (*big.Int, error) {
	var out []interface{}
	err := _Vault.contract.Call(opts, &out, "tokenCount")

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// TokenCount is a free data retrieval call binding the contract method 0x9f181b5e.
//
// Solidity: function tokenCount() view returns(uint256)
func (_Vault *VaultSession) TokenCount() (*big.Int, error) {
	return _Vault.Contract.TokenCount(&_Vault.CallOpts)
}

// TokenCount is a free data retrieval call binding the contract method 0x9f181b5e.
//
// Solidity: function tokenCount() view returns(uint256)
func (_Vault *VaultCallerSession) TokenCount() (*big.Int, error) {
	return _Vault.Contract.TokenCount(&_Vault.CallOpts)
}

// AddToken is a paid mutator transaction binding the contract method 0xd48bfca7.
//
// Solidity: function addToken(address token) returns()
func (_Vault *VaultTransactor) AddToken(opts *bind.TransactOpts, token common.Address) (*types.Transaction, error) {
	return _Vault.contract.Transact(opts, "addToken", token)
}

// AddToken is a paid mutator transaction binding the contract method 0xd48bfca7.
//
// Solidity: function addToken(address token) returns()
func (_Vault *VaultSession) AddToken(token common.Address) (*types.Transaction, error) {
	return _Vault.Contract.AddToken(&_Vault.TransactOpts, token)
}

// AddToken is a paid mutator transaction binding the contract method 0xd48bfca7.
//
// Solidity: function addToken(address token) returns()
func (_Vault *VaultTransactorSession) AddToken(token common.Address) (*types.Transaction, error) {
	return _Vault.Contract.AddToken(&_Vault.TransactOpts, token)
}

// ApplyForceWithdraw is a paid mutator transaction binding the contract method 0xc7f92fc7.
//
// Solidity: function applyForceWithdraw() returns()
func (_Vault *VaultTransactor) ApplyForceWithdraw(opts *bind.TransactOpts) (*types.Transaction, error) {
	return _Vault.contract.Transact(opts, "applyForceWithdraw")
}

// ApplyForceWithdraw is a paid mutator transaction binding the contract method 0xc7f92fc7.
//
// Solidity: function applyForceWithdraw() returns()
func (_Vault *VaultSession) ApplyForceWithdraw() (*types.Transaction, error) {
	return _Vault.Contract.ApplyForceWithdraw(&_Vault.TransactOpts)
}

// ApplyForceWithdraw is a paid mutator transaction binding the contract method 0xc7f92fc7.
//
// Solidity: function applyForceWithdraw() returns()
func (_Vault *VaultTransactorSession) ApplyForceWithdraw() (*types.Transaction, error) {
	return _Vault.Contract.ApplyForceWithdraw(&_Vault.TransactOpts)
}

// Deposit is a paid mutator transaction binding the contract method 0x47e7ef24.
//
// Solidity: function deposit(address token, uint256 amount) payable returns()
func (_Vault *VaultTransactor) Deposit(opts *bind.TransactOpts, token common.Address, amount *big.Int) (*types.Transaction, error) {
	return _Vault.contract.Transact(opts, "deposit", token, amount)
}

// Deposit is a paid mutator transaction binding the contract method 0x47e7ef24.
//
// Solidity: function deposit(address token, uint256 amount) payable returns()
func (_Vault *VaultSession) Deposit(token common.Address, amount *big.Int) (*types.Transaction, error) {
	return _Vault.Contract.Deposit(&_Vault.TransactOpts, token, amount)
}

// Deposit is a paid mutator transaction binding the contract method 0x47e7ef24.
//
// Solidity: function deposit(address token, uint256 amount) payable returns()
func (_Vault *VaultTransactorSession) Deposit(token common.Address, amount *big.Int) (*types.Transaction, error) {
	return _Vault.Contract.Deposit(&_Vault.TransactOpts, token, amount)
}

// ForceWithdraw is a paid mutator transaction binding the contract method 0x7be80b39.
//
// Solidity: function forceWithdraw() returns()
func (_Vault *VaultTransactor) ForceWithdraw(opts *bind.TransactOpts) (*types.Transaction, error) {
	return _Vault.contract.Transact(opts, "forceWithdraw")
}

// ForceWithdraw is a paid mutator transaction binding the contract method 0x7be80b39.
//
// Solidity: function forceWithdraw() returns()
func (_Vault *VaultSession) ForceWithdraw() (*types.Transaction, error) {
	return _Vault.Contract.ForceWithdraw(&_Vault.TransactOpts)
}

// ForceWithdraw is a paid mutator transaction binding the contract method 0x7be80b39.
//
// Solidity: function forceWithdraw() returns()
func (_Vault *VaultTransactorSession) ForceWithdraw() (*types.Transaction, error) {
	return _Vault.Contract.ForceWithdraw(&_Vault.TransactOpts)
}

// RenounceOwnership is a paid mutator transaction binding the contract method 0x715018a6.
//
// Solidity: function renounceOwnership() returns()
func (_Vault *VaultTransactor) RenounceOwnership(opts *bind.TransactOpts) (*types.Transaction, error) {
	return _Vault.contract.Transact(opts, "renounceOwnership")
}

// RenounceOwnership is a paid mutator transaction binding the contract method 0x715018a6.
//
// Solidity: function renounceOwnership() returns()
func (_Vault *VaultSession) RenounceOwnership() (*types.Transaction, error) {
	return _Vault.Contract.RenounceOwnership(&_Vault.TransactOpts)
}

// RenounceOwnership is a paid mutator transaction binding the contract method 0x715018a6.
//
// Solidity: function renounceOwnership() returns()
func (_Vault *VaultTransactorSession) RenounceOwnership() (*types.Transaction, error) {
	return _Vault.Contract.RenounceOwnership(&_Vault.TransactOpts)
}

// SettleTransfer is a paid mutator transaction binding the contract method 0xbb8509fa.
//
// Solidity: function settleTransfer(address token, address from, address to, uint256 amount, bytes32 settleId, bytes32 tradeId) returns()
func (_Vault *VaultTransactor) SettleTransfer(opts *bind.TransactOpts, token common.Address, from common.Address, to common.Address, amount *big.Int, settleId [32]byte, tradeId [32]byte) (*types.Transaction, error) {
	return _Vault.contract.Transact(opts, "settleTransfer", token, from, to, amount, settleId, tradeId)
}

// SettleTransfer is a paid mutator transaction binding the contract method 0xbb8509fa.
//
// Solidity: function settleTransfer(address token, address from, address to, uint256 amount, bytes32 settleId, bytes32 tradeId) returns()
func (_Vault *VaultSession) SettleTransfer(token common.Address, from common.Address, to common.Address, amount *big.Int, settleId [32]byte, tradeId [32]byte) (*types.Transaction, error) {
	return _Vault.Contract.SettleTransfer(&_Vault.TransactOpts, token, from, to, amount, settleId, tradeId)
}

// SettleTransfer is a paid mutator transaction binding the contract method 0xbb8509fa.
//
// Solidity: function settleTransfer(address token, address from, address to, uint256 amount, bytes32 settleId, bytes32 tradeId) returns()
func (_Vault *VaultTransactorSession) SettleTransfer(token common.Address, from common.Address, to common.Address, amount *big.Int, settleId [32]byte, tradeId [32]byte) (*types.Transaction, error) {
	return _Vault.Contract.SettleTransfer(&_Vault.TransactOpts, token, from, to, amount, settleId, tradeId)
}

// TransferOwnership is a paid mutator transaction binding the contract method 0xf2fde38b.
//
// Solidity: function transferOwnership(address newOwner) returns()
func (_Vault *VaultTransactor) TransferOwnership(opts *bind.TransactOpts, newOwner common.Address) (*types.Transaction, error) {
	return _Vault.contract.Transact(opts, "transferOwnership", newOwner)
}

// TransferOwnership is a paid mutator transaction binding the contract method 0xf2fde38b.
//
// Solidity: function transferOwnership(address newOwner) returns()
func (_Vault *VaultSession) TransferOwnership(newOwner common.Address) (*types.Transaction, error) {
	return _Vault.Contract.TransferOwnership(&_Vault.TransactOpts, newOwner)
}

// TransferOwnership is a paid mutator transaction binding the contract method 0xf2fde38b.
//
// Solidity: function transferOwnership(address newOwner) returns()
func (_Vault *VaultTransactorSession) TransferOwnership(newOwner common.Address) (*types.Transaction, error) {
	return _Vault.Contract.TransferOwnership(&_Vault.TransactOpts, newOwner)
}

// UpdateSettleContractAddr is a paid mutator transaction binding the contract method 0x84701491.
//
// Solidity: function updateSettleContractAddr(address newAddr) returns()
func (_Vault *VaultTransactor) UpdateSettleContractAddr(opts *bind.TransactOpts, newAddr common.Address) (*types.Transaction, error) {
	return _Vault.contract.Transact(opts, "updateSettleContractAddr", newAddr)
}

// UpdateSettleContractAddr is a paid mutator transaction binding the contract method 0x84701491.
//
// Solidity: function updateSettleContractAddr(address newAddr) returns()
func (_Vault *VaultSession) UpdateSettleContractAddr(newAddr common.Address) (*types.Transaction, error) {
	return _Vault.Contract.UpdateSettleContractAddr(&_Vault.TransactOpts, newAddr)
}

// UpdateSettleContractAddr is a paid mutator transaction binding the contract method 0x84701491.
//
// Solidity: function updateSettleContractAddr(address newAddr) returns()
func (_Vault *VaultTransactorSession) UpdateSettleContractAddr(newAddr common.Address) (*types.Transaction, error) {
	return _Vault.Contract.UpdateSettleContractAddr(&_Vault.TransactOpts, newAddr)
}

// WithdrawByAdmin is a paid mutator transaction binding the contract method 0x0e4ae778.
//
// Solidity: function withdrawByAdmin(address user, address token, uint256 amount, bytes32 withdrawId, uint256 expireAt, bytes sig) returns()
func (_Vault *VaultTransactor) WithdrawByAdmin(opts *bind.TransactOpts, user common.Address, token common.Address, amount *big.Int, withdrawId [32]byte, expireAt *big.Int, sig []byte) (*types.Transaction, error) {
	return _Vault.contract.Transact(opts, "withdrawByAdmin", user, token, amount, withdrawId, expireAt, sig)
}

// WithdrawByAdmin is a paid mutator transaction binding the contract method 0x0e4ae778.
//
// Solidity: function withdrawByAdmin(address user, address token, uint256 amount, bytes32 withdrawId, uint256 expireAt, bytes sig) returns()
func (_Vault *VaultSession) WithdrawByAdmin(user common.Address, token common.Address, amount *big.Int, withdrawId [32]byte, expireAt *big.Int, sig []byte) (*types.Transaction, error) {
	return _Vault.Contract.WithdrawByAdmin(&_Vault.TransactOpts, user, token, amount, withdrawId, expireAt, sig)
}

// WithdrawByAdmin is a paid mutator transaction binding the contract method 0x0e4ae778.
//
// Solidity: function withdrawByAdmin(address user, address token, uint256 amount, bytes32 withdrawId, uint256 expireAt, bytes sig) returns()
func (_Vault *VaultTransactorSession) WithdrawByAdmin(user common.Address, token common.Address, amount *big.Int, withdrawId [32]byte, expireAt *big.Int, sig []byte) (*types.Transaction, error) {
	return _Vault.Contract.WithdrawByAdmin(&_Vault.TransactOpts, user, token, amount, withdrawId, expireAt, sig)
}

// Fallback is a paid mutator transaction binding the contract fallback function.
//
// Solidity: fallback() payable returns()
func (_Vault *VaultTransactor) Fallback(opts *bind.TransactOpts, calldata []byte) (*types.Transaction, error) {
	return _Vault.contract.RawTransact(opts, calldata)
}

// Fallback is a paid mutator transaction binding the contract fallback function.
//
// Solidity: fallback() payable returns()
func (_Vault *VaultSession) Fallback(calldata []byte) (*types.Transaction, error) {
	return _Vault.Contract.Fallback(&_Vault.TransactOpts, calldata)
}

// Fallback is a paid mutator transaction binding the contract fallback function.
//
// Solidity: fallback() payable returns()
func (_Vault *VaultTransactorSession) Fallback(calldata []byte) (*types.Transaction, error) {
	return _Vault.Contract.Fallback(&_Vault.TransactOpts, calldata)
}

// Receive is a paid mutator transaction binding the contract receive function.
//
// Solidity: receive() payable returns()
func (_Vault *VaultTransactor) Receive(opts *bind.TransactOpts) (*types.Transaction, error) {
	return _Vault.contract.RawTransact(opts, nil) // calldata is disallowed for receive function
}

// Receive is a paid mutator transaction binding the contract receive function.
//
// Solidity: receive() payable returns()
func (_Vault *VaultSession) Receive() (*types.Transaction, error) {
	return _Vault.Contract.Receive(&_Vault.TransactOpts)
}

// Receive is a paid mutator transaction binding the contract receive function.
//
// Solidity: receive() payable returns()
func (_Vault *VaultTransactorSession) Receive() (*types.Transaction, error) {
	return _Vault.Contract.Receive(&_Vault.TransactOpts)
}

// VaultAddTokenEventIterator is returned from FilterAddTokenEvent and is used to iterate over the raw logs and unpacked data for AddTokenEvent events raised by the Vault contract.
type VaultAddTokenEventIterator struct {
	Event *VaultAddTokenEvent // Event containing the contract specifics and raw log

	contract *bind.BoundContract // Generic contract to use for unpacking event data
	event    string              // Event name to use for unpacking event data

	logs chan types.Log        // Log channel receiving the found contract events
	sub  ethereum.Subscription // Subscription for errors, completion and termination
	done bool                  // Whether the subscription completed delivering logs
	fail error                 // Occurred error to stop iteration
}

// Next advances the iterator to the subsequent event, returning whether there
// are any more events found. In case of a retrieval or parsing error, false is
// returned and Error() can be queried for the exact failure.
func (it *VaultAddTokenEventIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(VaultAddTokenEvent)
			if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
				it.fail = err
				return false
			}
			it.Event.Raw = log
			return true

		default:
			return false
		}
	}
	// Iterator still in progress, wait for either a data or an error event
	select {
	case log := <-it.logs:
		it.Event = new(VaultAddTokenEvent)
		if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
			it.fail = err
			return false
		}
		it.Event.Raw = log
		return true

	case err := <-it.sub.Err():
		it.done = true
		it.fail = err
		return it.Next()
	}
}

// Error returns any retrieval or parsing error occurred during filtering.
func (it *VaultAddTokenEventIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *VaultAddTokenEventIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// VaultAddTokenEvent represents a AddTokenEvent event raised by the Vault contract.
type VaultAddTokenEvent struct {
	Token common.Address
	Raw   types.Log // Blockchain specific contextual infos
}

// FilterAddTokenEvent is a free log retrieval operation binding the contract event 0xca42a4201c11ccc341dd7ab86d8309719300acccdf8de4ce093d0128e69a50a1.
//
// Solidity: event AddTokenEvent(address indexed token)
func (_Vault *VaultFilterer) FilterAddTokenEvent(opts *bind.FilterOpts, token []common.Address) (*VaultAddTokenEventIterator, error) {

	var tokenRule []interface{}
	for _, tokenItem := range token {
		tokenRule = append(tokenRule, tokenItem)
	}

	logs, sub, err := _Vault.contract.FilterLogs(opts, "AddTokenEvent", tokenRule)
	if err != nil {
		return nil, err
	}
	return &VaultAddTokenEventIterator{contract: _Vault.contract, event: "AddTokenEvent", logs: logs, sub: sub}, nil
}

// WatchAddTokenEvent is a free log subscription operation binding the contract event 0xca42a4201c11ccc341dd7ab86d8309719300acccdf8de4ce093d0128e69a50a1.
//
// Solidity: event AddTokenEvent(address indexed token)
func (_Vault *VaultFilterer) WatchAddTokenEvent(opts *bind.WatchOpts, sink chan<- *VaultAddTokenEvent, token []common.Address) (event.Subscription, error) {

	var tokenRule []interface{}
	for _, tokenItem := range token {
		tokenRule = append(tokenRule, tokenItem)
	}

	logs, sub, err := _Vault.contract.WatchLogs(opts, "AddTokenEvent", tokenRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(VaultAddTokenEvent)
				if err := _Vault.contract.UnpackLog(event, "AddTokenEvent", log); err != nil {
					// If the signature doesn't match, skip this log.
					if errors.Is(err, bind.ErrEventSignatureMismatch) {
						continue
					}
					return err
				}
				event.Raw = log

				select {
				case sink <- event:
				case err := <-sub.Err():
					return err
				case <-quit:
					return nil
				}
			case err := <-sub.Err():
				return err
			case <-quit:
				return nil
			}
		}
	}), nil
}

// ParseAddTokenEvent is a log parse operation binding the contract event 0xca42a4201c11ccc341dd7ab86d8309719300acccdf8de4ce093d0128e69a50a1.
//
// Solidity: event AddTokenEvent(address indexed token)
func (_Vault *VaultFilterer) ParseAddTokenEvent(log types.Log) (*VaultAddTokenEvent, error) {
	event := new(VaultAddTokenEvent)
	if err := _Vault.contract.UnpackLog(event, "AddTokenEvent", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// VaultApplyForceWithdrawEventIterator is returned from FilterApplyForceWithdrawEvent and is used to iterate over the raw logs and unpacked data for ApplyForceWithdrawEvent events raised by the Vault contract.
type VaultApplyForceWithdrawEventIterator struct {
	Event *VaultApplyForceWithdrawEvent // Event containing the contract specifics and raw log

	contract *bind.BoundContract // Generic contract to use for unpacking event data
	event    string              // Event name to use for unpacking event data

	logs chan types.Log        // Log channel receiving the found contract events
	sub  ethereum.Subscription // Subscription for errors, completion and termination
	done bool                  // Whether the subscription completed delivering logs
	fail error                 // Occurred error to stop iteration
}

// Next advances the iterator to the subsequent event, returning whether there
// are any more events found. In case of a retrieval or parsing error, false is
// returned and Error() can be queried for the exact failure.
func (it *VaultApplyForceWithdrawEventIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(VaultApplyForceWithdrawEvent)
			if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
				it.fail = err
				return false
			}
			it.Event.Raw = log
			return true

		default:
			return false
		}
	}
	// Iterator still in progress, wait for either a data or an error event
	select {
	case log := <-it.logs:
		it.Event = new(VaultApplyForceWithdrawEvent)
		if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
			it.fail = err
			return false
		}
		it.Event.Raw = log
		return true

	case err := <-it.sub.Err():
		it.done = true
		it.fail = err
		return it.Next()
	}
}

// Error returns any retrieval or parsing error occurred during filtering.
func (it *VaultApplyForceWithdrawEventIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *VaultApplyForceWithdrawEventIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// VaultApplyForceWithdrawEvent represents a ApplyForceWithdrawEvent event raised by the Vault contract.
type VaultApplyForceWithdrawEvent struct {
	User common.Address
	Raw  types.Log // Blockchain specific contextual infos
}

// FilterApplyForceWithdrawEvent is a free log retrieval operation binding the contract event 0x3764045f902ca657fdd3580209e396132b6eef4bfc3bceb48eac9db9784af942.
//
// Solidity: event ApplyForceWithdrawEvent(address indexed user)
func (_Vault *VaultFilterer) FilterApplyForceWithdrawEvent(opts *bind.FilterOpts, user []common.Address) (*VaultApplyForceWithdrawEventIterator, error) {

	var userRule []interface{}
	for _, userItem := range user {
		userRule = append(userRule, userItem)
	}

	logs, sub, err := _Vault.contract.FilterLogs(opts, "ApplyForceWithdrawEvent", userRule)
	if err != nil {
		return nil, err
	}
	return &VaultApplyForceWithdrawEventIterator{contract: _Vault.contract, event: "ApplyForceWithdrawEvent", logs: logs, sub: sub}, nil
}

// WatchApplyForceWithdrawEvent is a free log subscription operation binding the contract event 0x3764045f902ca657fdd3580209e396132b6eef4bfc3bceb48eac9db9784af942.
//
// Solidity: event ApplyForceWithdrawEvent(address indexed user)
func (_Vault *VaultFilterer) WatchApplyForceWithdrawEvent(opts *bind.WatchOpts, sink chan<- *VaultApplyForceWithdrawEvent, user []common.Address) (event.Subscription, error) {

	var userRule []interface{}
	for _, userItem := range user {
		userRule = append(userRule, userItem)
	}

	logs, sub, err := _Vault.contract.WatchLogs(opts, "ApplyForceWithdrawEvent", userRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(VaultApplyForceWithdrawEvent)
				if err := _Vault.contract.UnpackLog(event, "ApplyForceWithdrawEvent", log); err != nil {
					// If the signature doesn't match, skip this log.
					if errors.Is(err, bind.ErrEventSignatureMismatch) {
						continue
					}
					return err
				}
				event.Raw = log

				select {
				case sink <- event:
				case err := <-sub.Err():
					return err
				case <-quit:
					return nil
				}
			case err := <-sub.Err():
				return err
			case <-quit:
				return nil
			}
		}
	}), nil
}

// ParseApplyForceWithdrawEvent is a log parse operation binding the contract event 0x3764045f902ca657fdd3580209e396132b6eef4bfc3bceb48eac9db9784af942.
//
// Solidity: event ApplyForceWithdrawEvent(address indexed user)
func (_Vault *VaultFilterer) ParseApplyForceWithdrawEvent(log types.Log) (*VaultApplyForceWithdrawEvent, error) {
	event := new(VaultApplyForceWithdrawEvent)
	if err := _Vault.contract.UnpackLog(event, "ApplyForceWithdrawEvent", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// VaultDepositEventIterator is returned from FilterDepositEvent and is used to iterate over the raw logs and unpacked data for DepositEvent events raised by the Vault contract.
type VaultDepositEventIterator struct {
	Event *VaultDepositEvent // Event containing the contract specifics and raw log

	contract *bind.BoundContract // Generic contract to use for unpacking event data
	event    string              // Event name to use for unpacking event data

	logs chan types.Log        // Log channel receiving the found contract events
	sub  ethereum.Subscription // Subscription for errors, completion and termination
	done bool                  // Whether the subscription completed delivering logs
	fail error                 // Occurred error to stop iteration
}

// Next advances the iterator to the subsequent event, returning whether there
// are any more events found. In case of a retrieval or parsing error, false is
// returned and Error() can be queried for the exact failure.
func (it *VaultDepositEventIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(VaultDepositEvent)
			if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
				it.fail = err
				return false
			}
			it.Event.Raw = log
			return true

		default:
			return false
		}
	}
	// Iterator still in progress, wait for either a data or an error event
	select {
	case log := <-it.logs:
		it.Event = new(VaultDepositEvent)
		if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
			it.fail = err
			return false
		}
		it.Event.Raw = log
		return true

	case err := <-it.sub.Err():
		it.done = true
		it.fail = err
		return it.Next()
	}
}

// Error returns any retrieval or parsing error occurred during filtering.
func (it *VaultDepositEventIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *VaultDepositEventIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// VaultDepositEvent represents a DepositEvent event raised by the Vault contract.
type VaultDepositEvent struct {
	User   common.Address
	Token  common.Address
	Amount *big.Int
	Raw    types.Log // Blockchain specific contextual infos
}

// FilterDepositEvent is a free log retrieval operation binding the contract event 0x01bee1bfa4116bd0440a1108ef6cb6a2f6eb9b611d8f53260aec20d39e84ee88.
//
// Solidity: event DepositEvent(address indexed user, address indexed token, uint256 amount)
func (_Vault *VaultFilterer) FilterDepositEvent(opts *bind.FilterOpts, user []common.Address, token []common.Address) (*VaultDepositEventIterator, error) {

	var userRule []interface{}
	for _, userItem := range user {
		userRule = append(userRule, userItem)
	}
	var tokenRule []interface{}
	for _, tokenItem := range token {
		tokenRule = append(tokenRule, tokenItem)
	}

	logs, sub, err := _Vault.contract.FilterLogs(opts, "DepositEvent", userRule, tokenRule)
	if err != nil {
		return nil, err
	}
	return &VaultDepositEventIterator{contract: _Vault.contract, event: "DepositEvent", logs: logs, sub: sub}, nil
}

// WatchDepositEvent is a free log subscription operation binding the contract event 0x01bee1bfa4116bd0440a1108ef6cb6a2f6eb9b611d8f53260aec20d39e84ee88.
//
// Solidity: event DepositEvent(address indexed user, address indexed token, uint256 amount)
func (_Vault *VaultFilterer) WatchDepositEvent(opts *bind.WatchOpts, sink chan<- *VaultDepositEvent, user []common.Address, token []common.Address) (event.Subscription, error) {

	var userRule []interface{}
	for _, userItem := range user {
		userRule = append(userRule, userItem)
	}
	var tokenRule []interface{}
	for _, tokenItem := range token {
		tokenRule = append(tokenRule, tokenItem)
	}

	logs, sub, err := _Vault.contract.WatchLogs(opts, "DepositEvent", userRule, tokenRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(VaultDepositEvent)
				if err := _Vault.contract.UnpackLog(event, "DepositEvent", log); err != nil {
					// If the signature doesn't match, skip this log.
					if errors.Is(err, bind.ErrEventSignatureMismatch) {
						continue
					}
					return err
				}
				event.Raw = log

				select {
				case sink <- event:
				case err := <-sub.Err():
					return err
				case <-quit:
					return nil
				}
			case err := <-sub.Err():
				return err
			case <-quit:
				return nil
			}
		}
	}), nil
}

// ParseDepositEvent is a log parse operation binding the contract event 0x01bee1bfa4116bd0440a1108ef6cb6a2f6eb9b611d8f53260aec20d39e84ee88.
//
// Solidity: event DepositEvent(address indexed user, address indexed token, uint256 amount)
func (_Vault *VaultFilterer) ParseDepositEvent(log types.Log) (*VaultDepositEvent, error) {
	event := new(VaultDepositEvent)
	if err := _Vault.contract.UnpackLog(event, "DepositEvent", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// VaultEIP712DomainChangedIterator is returned from FilterEIP712DomainChanged and is used to iterate over the raw logs and unpacked data for EIP712DomainChanged events raised by the Vault contract.
type VaultEIP712DomainChangedIterator struct {
	Event *VaultEIP712DomainChanged // Event containing the contract specifics and raw log

	contract *bind.BoundContract // Generic contract to use for unpacking event data
	event    string              // Event name to use for unpacking event data

	logs chan types.Log        // Log channel receiving the found contract events
	sub  ethereum.Subscription // Subscription for errors, completion and termination
	done bool                  // Whether the subscription completed delivering logs
	fail error                 // Occurred error to stop iteration
}

// Next advances the iterator to the subsequent event, returning whether there
// are any more events found. In case of a retrieval or parsing error, false is
// returned and Error() can be queried for the exact failure.
func (it *VaultEIP712DomainChangedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(VaultEIP712DomainChanged)
			if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
				it.fail = err
				return false
			}
			it.Event.Raw = log
			return true

		default:
			return false
		}
	}
	// Iterator still in progress, wait for either a data or an error event
	select {
	case log := <-it.logs:
		it.Event = new(VaultEIP712DomainChanged)
		if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
			it.fail = err
			return false
		}
		it.Event.Raw = log
		return true

	case err := <-it.sub.Err():
		it.done = true
		it.fail = err
		return it.Next()
	}
}

// Error returns any retrieval or parsing error occurred during filtering.
func (it *VaultEIP712DomainChangedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *VaultEIP712DomainChangedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// VaultEIP712DomainChanged represents a EIP712DomainChanged event raised by the Vault contract.
type VaultEIP712DomainChanged struct {
	Raw types.Log // Blockchain specific contextual infos
}

// FilterEIP712DomainChanged is a free log retrieval operation binding the contract event 0x0a6387c9ea3628b88a633bb4f3b151770f70085117a15f9bf3787cda53f13d31.
//
// Solidity: event EIP712DomainChanged()
func (_Vault *VaultFilterer) FilterEIP712DomainChanged(opts *bind.FilterOpts) (*VaultEIP712DomainChangedIterator, error) {

	logs, sub, err := _Vault.contract.FilterLogs(opts, "EIP712DomainChanged")
	if err != nil {
		return nil, err
	}
	return &VaultEIP712DomainChangedIterator{contract: _Vault.contract, event: "EIP712DomainChanged", logs: logs, sub: sub}, nil
}

// WatchEIP712DomainChanged is a free log subscription operation binding the contract event 0x0a6387c9ea3628b88a633bb4f3b151770f70085117a15f9bf3787cda53f13d31.
//
// Solidity: event EIP712DomainChanged()
func (_Vault *VaultFilterer) WatchEIP712DomainChanged(opts *bind.WatchOpts, sink chan<- *VaultEIP712DomainChanged) (event.Subscription, error) {

	logs, sub, err := _Vault.contract.WatchLogs(opts, "EIP712DomainChanged")
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(VaultEIP712DomainChanged)
				if err := _Vault.contract.UnpackLog(event, "EIP712DomainChanged", log); err != nil {
					// If the signature doesn't match, skip this log.
					if errors.Is(err, bind.ErrEventSignatureMismatch) {
						continue
					}
					return err
				}
				event.Raw = log

				select {
				case sink <- event:
				case err := <-sub.Err():
					return err
				case <-quit:
					return nil
				}
			case err := <-sub.Err():
				return err
			case <-quit:
				return nil
			}
		}
	}), nil
}

// ParseEIP712DomainChanged is a log parse operation binding the contract event 0x0a6387c9ea3628b88a633bb4f3b151770f70085117a15f9bf3787cda53f13d31.
//
// Solidity: event EIP712DomainChanged()
func (_Vault *VaultFilterer) ParseEIP712DomainChanged(log types.Log) (*VaultEIP712DomainChanged, error) {
	event := new(VaultEIP712DomainChanged)
	if err := _Vault.contract.UnpackLog(event, "EIP712DomainChanged", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// VaultForceWithdrawEventIterator is returned from FilterForceWithdrawEvent and is used to iterate over the raw logs and unpacked data for ForceWithdrawEvent events raised by the Vault contract.
type VaultForceWithdrawEventIterator struct {
	Event *VaultForceWithdrawEvent // Event containing the contract specifics and raw log

	contract *bind.BoundContract // Generic contract to use for unpacking event data
	event    string              // Event name to use for unpacking event data

	logs chan types.Log        // Log channel receiving the found contract events
	sub  ethereum.Subscription // Subscription for errors, completion and termination
	done bool                  // Whether the subscription completed delivering logs
	fail error                 // Occurred error to stop iteration
}

// Next advances the iterator to the subsequent event, returning whether there
// are any more events found. In case of a retrieval or parsing error, false is
// returned and Error() can be queried for the exact failure.
func (it *VaultForceWithdrawEventIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(VaultForceWithdrawEvent)
			if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
				it.fail = err
				return false
			}
			it.Event.Raw = log
			return true

		default:
			return false
		}
	}
	// Iterator still in progress, wait for either a data or an error event
	select {
	case log := <-it.logs:
		it.Event = new(VaultForceWithdrawEvent)
		if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
			it.fail = err
			return false
		}
		it.Event.Raw = log
		return true

	case err := <-it.sub.Err():
		it.done = true
		it.fail = err
		return it.Next()
	}
}

// Error returns any retrieval or parsing error occurred during filtering.
func (it *VaultForceWithdrawEventIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *VaultForceWithdrawEventIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// VaultForceWithdrawEvent represents a ForceWithdrawEvent event raised by the Vault contract.
type VaultForceWithdrawEvent struct {
	User common.Address
	Raw  types.Log // Blockchain specific contextual infos
}

// FilterForceWithdrawEvent is a free log retrieval operation binding the contract event 0x0d20db8c316b18b85b1517b8995178e6abf91b6d6757724d814058eb697d1cfc.
//
// Solidity: event ForceWithdrawEvent(address indexed user)
func (_Vault *VaultFilterer) FilterForceWithdrawEvent(opts *bind.FilterOpts, user []common.Address) (*VaultForceWithdrawEventIterator, error) {

	var userRule []interface{}
	for _, userItem := range user {
		userRule = append(userRule, userItem)
	}

	logs, sub, err := _Vault.contract.FilterLogs(opts, "ForceWithdrawEvent", userRule)
	if err != nil {
		return nil, err
	}
	return &VaultForceWithdrawEventIterator{contract: _Vault.contract, event: "ForceWithdrawEvent", logs: logs, sub: sub}, nil
}

// WatchForceWithdrawEvent is a free log subscription operation binding the contract event 0x0d20db8c316b18b85b1517b8995178e6abf91b6d6757724d814058eb697d1cfc.
//
// Solidity: event ForceWithdrawEvent(address indexed user)
func (_Vault *VaultFilterer) WatchForceWithdrawEvent(opts *bind.WatchOpts, sink chan<- *VaultForceWithdrawEvent, user []common.Address) (event.Subscription, error) {

	var userRule []interface{}
	for _, userItem := range user {
		userRule = append(userRule, userItem)
	}

	logs, sub, err := _Vault.contract.WatchLogs(opts, "ForceWithdrawEvent", userRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(VaultForceWithdrawEvent)
				if err := _Vault.contract.UnpackLog(event, "ForceWithdrawEvent", log); err != nil {
					// If the signature doesn't match, skip this log.
					if errors.Is(err, bind.ErrEventSignatureMismatch) {
						continue
					}
					return err
				}
				event.Raw = log

				select {
				case sink <- event:
				case err := <-sub.Err():
					return err
				case <-quit:
					return nil
				}
			case err := <-sub.Err():
				return err
			case <-quit:
				return nil
			}
		}
	}), nil
}

// ParseForceWithdrawEvent is a log parse operation binding the contract event 0x0d20db8c316b18b85b1517b8995178e6abf91b6d6757724d814058eb697d1cfc.
//
// Solidity: event ForceWithdrawEvent(address indexed user)
func (_Vault *VaultFilterer) ParseForceWithdrawEvent(log types.Log) (*VaultForceWithdrawEvent, error) {
	event := new(VaultForceWithdrawEvent)
	if err := _Vault.contract.UnpackLog(event, "ForceWithdrawEvent", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// VaultOwnershipTransferredIterator is returned from FilterOwnershipTransferred and is used to iterate over the raw logs and unpacked data for OwnershipTransferred events raised by the Vault contract.
type VaultOwnershipTransferredIterator struct {
	Event *VaultOwnershipTransferred // Event containing the contract specifics and raw log

	contract *bind.BoundContract // Generic contract to use for unpacking event data
	event    string              // Event name to use for unpacking event data

	logs chan types.Log        // Log channel receiving the found contract events
	sub  ethereum.Subscription // Subscription for errors, completion and termination
	done bool                  // Whether the subscription completed delivering logs
	fail error                 // Occurred error to stop iteration
}

// Next advances the iterator to the subsequent event, returning whether there
// are any more events found. In case of a retrieval or parsing error, false is
// returned and Error() can be queried for the exact failure.
func (it *VaultOwnershipTransferredIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(VaultOwnershipTransferred)
			if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
				it.fail = err
				return false
			}
			it.Event.Raw = log
			return true

		default:
			return false
		}
	}
	// Iterator still in progress, wait for either a data or an error event
	select {
	case log := <-it.logs:
		it.Event = new(VaultOwnershipTransferred)
		if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
			it.fail = err
			return false
		}
		it.Event.Raw = log
		return true

	case err := <-it.sub.Err():
		it.done = true
		it.fail = err
		return it.Next()
	}
}

// Error returns any retrieval or parsing error occurred during filtering.
func (it *VaultOwnershipTransferredIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *VaultOwnershipTransferredIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// VaultOwnershipTransferred represents a OwnershipTransferred event raised by the Vault contract.
type VaultOwnershipTransferred struct {
	PreviousOwner common.Address
	NewOwner      common.Address
	Raw           types.Log // Blockchain specific contextual infos
}

// FilterOwnershipTransferred is a free log retrieval operation binding the contract event 0x8be0079c531659141344cd1fd0a4f28419497f9722a3daafe3b4186f6b6457e0.
//
// Solidity: event OwnershipTransferred(address indexed previousOwner, address indexed newOwner)
func (_Vault *VaultFilterer) FilterOwnershipTransferred(opts *bind.FilterOpts, previousOwner []common.Address, newOwner []common.Address) (*VaultOwnershipTransferredIterator, error) {

	var previousOwnerRule []interface{}
	for _, previousOwnerItem := range previousOwner {
		previousOwnerRule = append(previousOwnerRule, previousOwnerItem)
	}
	var newOwnerRule []interface{}
	for _, newOwnerItem := range newOwner {
		newOwnerRule = append(newOwnerRule, newOwnerItem)
	}

	logs, sub, err := _Vault.contract.FilterLogs(opts, "OwnershipTransferred", previousOwnerRule, newOwnerRule)
	if err != nil {
		return nil, err
	}
	return &VaultOwnershipTransferredIterator{contract: _Vault.contract, event: "OwnershipTransferred", logs: logs, sub: sub}, nil
}

// WatchOwnershipTransferred is a free log subscription operation binding the contract event 0x8be0079c531659141344cd1fd0a4f28419497f9722a3daafe3b4186f6b6457e0.
//
// Solidity: event OwnershipTransferred(address indexed previousOwner, address indexed newOwner)
func (_Vault *VaultFilterer) WatchOwnershipTransferred(opts *bind.WatchOpts, sink chan<- *VaultOwnershipTransferred, previousOwner []common.Address, newOwner []common.Address) (event.Subscription, error) {

	var previousOwnerRule []interface{}
	for _, previousOwnerItem := range previousOwner {
		previousOwnerRule = append(previousOwnerRule, previousOwnerItem)
	}
	var newOwnerRule []interface{}
	for _, newOwnerItem := range newOwner {
		newOwnerRule = append(newOwnerRule, newOwnerItem)
	}

	logs, sub, err := _Vault.contract.WatchLogs(opts, "OwnershipTransferred", previousOwnerRule, newOwnerRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(VaultOwnershipTransferred)
				if err := _Vault.contract.UnpackLog(event, "OwnershipTransferred", log); err != nil {
					// If the signature doesn't match, skip this log.
					if errors.Is(err, bind.ErrEventSignatureMismatch) {
						continue
					}
					return err
				}
				event.Raw = log

				select {
				case sink <- event:
				case err := <-sub.Err():
					return err
				case <-quit:
					return nil
				}
			case err := <-sub.Err():
				return err
			case <-quit:
				return nil
			}
		}
	}), nil
}

// ParseOwnershipTransferred is a log parse operation binding the contract event 0x8be0079c531659141344cd1fd0a4f28419497f9722a3daafe3b4186f6b6457e0.
//
// Solidity: event OwnershipTransferred(address indexed previousOwner, address indexed newOwner)
func (_Vault *VaultFilterer) ParseOwnershipTransferred(log types.Log) (*VaultOwnershipTransferred, error) {
	event := new(VaultOwnershipTransferred)
	if err := _Vault.contract.UnpackLog(event, "OwnershipTransferred", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// VaultSettleContractAddrUpdateEventIterator is returned from FilterSettleContractAddrUpdateEvent and is used to iterate over the raw logs and unpacked data for SettleContractAddrUpdateEvent events raised by the Vault contract.
type VaultSettleContractAddrUpdateEventIterator struct {
	Event *VaultSettleContractAddrUpdateEvent // Event containing the contract specifics and raw log

	contract *bind.BoundContract // Generic contract to use for unpacking event data
	event    string              // Event name to use for unpacking event data

	logs chan types.Log        // Log channel receiving the found contract events
	sub  ethereum.Subscription // Subscription for errors, completion and termination
	done bool                  // Whether the subscription completed delivering logs
	fail error                 // Occurred error to stop iteration
}

// Next advances the iterator to the subsequent event, returning whether there
// are any more events found. In case of a retrieval or parsing error, false is
// returned and Error() can be queried for the exact failure.
func (it *VaultSettleContractAddrUpdateEventIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(VaultSettleContractAddrUpdateEvent)
			if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
				it.fail = err
				return false
			}
			it.Event.Raw = log
			return true

		default:
			return false
		}
	}
	// Iterator still in progress, wait for either a data or an error event
	select {
	case log := <-it.logs:
		it.Event = new(VaultSettleContractAddrUpdateEvent)
		if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
			it.fail = err
			return false
		}
		it.Event.Raw = log
		return true

	case err := <-it.sub.Err():
		it.done = true
		it.fail = err
		return it.Next()
	}
}

// Error returns any retrieval or parsing error occurred during filtering.
func (it *VaultSettleContractAddrUpdateEventIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *VaultSettleContractAddrUpdateEventIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// VaultSettleContractAddrUpdateEvent represents a SettleContractAddrUpdateEvent event raised by the Vault contract.
type VaultSettleContractAddrUpdateEvent struct {
	NewAddr common.Address
	OldAddr common.Address
	Raw     types.Log // Blockchain specific contextual infos
}

// FilterSettleContractAddrUpdateEvent is a free log retrieval operation binding the contract event 0xa09bcf231b447e120399c904ed0eb6b1e67e6de32d3e3f0e6ecfd0644a23d13b.
//
// Solidity: event SettleContractAddrUpdateEvent(address indexed newAddr, address indexed oldAddr)
func (_Vault *VaultFilterer) FilterSettleContractAddrUpdateEvent(opts *bind.FilterOpts, newAddr []common.Address, oldAddr []common.Address) (*VaultSettleContractAddrUpdateEventIterator, error) {

	var newAddrRule []interface{}
	for _, newAddrItem := range newAddr {
		newAddrRule = append(newAddrRule, newAddrItem)
	}
	var oldAddrRule []interface{}
	for _, oldAddrItem := range oldAddr {
		oldAddrRule = append(oldAddrRule, oldAddrItem)
	}

	logs, sub, err := _Vault.contract.FilterLogs(opts, "SettleContractAddrUpdateEvent", newAddrRule, oldAddrRule)
	if err != nil {
		return nil, err
	}
	return &VaultSettleContractAddrUpdateEventIterator{contract: _Vault.contract, event: "SettleContractAddrUpdateEvent", logs: logs, sub: sub}, nil
}

// WatchSettleContractAddrUpdateEvent is a free log subscription operation binding the contract event 0xa09bcf231b447e120399c904ed0eb6b1e67e6de32d3e3f0e6ecfd0644a23d13b.
//
// Solidity: event SettleContractAddrUpdateEvent(address indexed newAddr, address indexed oldAddr)
func (_Vault *VaultFilterer) WatchSettleContractAddrUpdateEvent(opts *bind.WatchOpts, sink chan<- *VaultSettleContractAddrUpdateEvent, newAddr []common.Address, oldAddr []common.Address) (event.Subscription, error) {

	var newAddrRule []interface{}
	for _, newAddrItem := range newAddr {
		newAddrRule = append(newAddrRule, newAddrItem)
	}
	var oldAddrRule []interface{}
	for _, oldAddrItem := range oldAddr {
		oldAddrRule = append(oldAddrRule, oldAddrItem)
	}

	logs, sub, err := _Vault.contract.WatchLogs(opts, "SettleContractAddrUpdateEvent", newAddrRule, oldAddrRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(VaultSettleContractAddrUpdateEvent)
				if err := _Vault.contract.UnpackLog(event, "SettleContractAddrUpdateEvent", log); err != nil {
					// If the signature doesn't match, skip this log.
					if errors.Is(err, bind.ErrEventSignatureMismatch) {
						continue
					}
					return err
				}
				event.Raw = log

				select {
				case sink <- event:
				case err := <-sub.Err():
					return err
				case <-quit:
					return nil
				}
			case err := <-sub.Err():
				return err
			case <-quit:
				return nil
			}
		}
	}), nil
}

// ParseSettleContractAddrUpdateEvent is a log parse operation binding the contract event 0xa09bcf231b447e120399c904ed0eb6b1e67e6de32d3e3f0e6ecfd0644a23d13b.
//
// Solidity: event SettleContractAddrUpdateEvent(address indexed newAddr, address indexed oldAddr)
func (_Vault *VaultFilterer) ParseSettleContractAddrUpdateEvent(log types.Log) (*VaultSettleContractAddrUpdateEvent, error) {
	event := new(VaultSettleContractAddrUpdateEvent)
	if err := _Vault.contract.UnpackLog(event, "SettleContractAddrUpdateEvent", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// VaultSettleTransferEventIterator is returned from FilterSettleTransferEvent and is used to iterate over the raw logs and unpacked data for SettleTransferEvent events raised by the Vault contract.
type VaultSettleTransferEventIterator struct {
	Event *VaultSettleTransferEvent // Event containing the contract specifics and raw log

	contract *bind.BoundContract // Generic contract to use for unpacking event data
	event    string              // Event name to use for unpacking event data

	logs chan types.Log        // Log channel receiving the found contract events
	sub  ethereum.Subscription // Subscription for errors, completion and termination
	done bool                  // Whether the subscription completed delivering logs
	fail error                 // Occurred error to stop iteration
}

// Next advances the iterator to the subsequent event, returning whether there
// are any more events found. In case of a retrieval or parsing error, false is
// returned and Error() can be queried for the exact failure.
func (it *VaultSettleTransferEventIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(VaultSettleTransferEvent)
			if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
				it.fail = err
				return false
			}
			it.Event.Raw = log
			return true

		default:
			return false
		}
	}
	// Iterator still in progress, wait for either a data or an error event
	select {
	case log := <-it.logs:
		it.Event = new(VaultSettleTransferEvent)
		if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
			it.fail = err
			return false
		}
		it.Event.Raw = log
		return true

	case err := <-it.sub.Err():
		it.done = true
		it.fail = err
		return it.Next()
	}
}

// Error returns any retrieval or parsing error occurred during filtering.
func (it *VaultSettleTransferEventIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *VaultSettleTransferEventIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// VaultSettleTransferEvent represents a SettleTransferEvent event raised by the Vault contract.
type VaultSettleTransferEvent struct {
	From     common.Address
	To       common.Address
	Token    common.Address
	Amount   *big.Int
	SettleId [32]byte
	TradeId  [32]byte
	Raw      types.Log // Blockchain specific contextual infos
}

// FilterSettleTransferEvent is a free log retrieval operation binding the contract event 0x64ad3e39d201e4130faf708e313a06db4dd40789aa747fc8f888a04f617ea6eb.
//
// Solidity: event SettleTransferEvent(address indexed from, address indexed to, address indexed token, uint256 amount, bytes32 settleId, bytes32 tradeId)
func (_Vault *VaultFilterer) FilterSettleTransferEvent(opts *bind.FilterOpts, from []common.Address, to []common.Address, token []common.Address) (*VaultSettleTransferEventIterator, error) {

	var fromRule []interface{}
	for _, fromItem := range from {
		fromRule = append(fromRule, fromItem)
	}
	var toRule []interface{}
	for _, toItem := range to {
		toRule = append(toRule, toItem)
	}
	var tokenRule []interface{}
	for _, tokenItem := range token {
		tokenRule = append(tokenRule, tokenItem)
	}

	logs, sub, err := _Vault.contract.FilterLogs(opts, "SettleTransferEvent", fromRule, toRule, tokenRule)
	if err != nil {
		return nil, err
	}
	return &VaultSettleTransferEventIterator{contract: _Vault.contract, event: "SettleTransferEvent", logs: logs, sub: sub}, nil
}

// WatchSettleTransferEvent is a free log subscription operation binding the contract event 0x64ad3e39d201e4130faf708e313a06db4dd40789aa747fc8f888a04f617ea6eb.
//
// Solidity: event SettleTransferEvent(address indexed from, address indexed to, address indexed token, uint256 amount, bytes32 settleId, bytes32 tradeId)
func (_Vault *VaultFilterer) WatchSettleTransferEvent(opts *bind.WatchOpts, sink chan<- *VaultSettleTransferEvent, from []common.Address, to []common.Address, token []common.Address) (event.Subscription, error) {

	var fromRule []interface{}
	for _, fromItem := range from {
		fromRule = append(fromRule, fromItem)
	}
	var toRule []interface{}
	for _, toItem := range to {
		toRule = append(toRule, toItem)
	}
	var tokenRule []interface{}
	for _, tokenItem := range token {
		tokenRule = append(tokenRule, tokenItem)
	}

	logs, sub, err := _Vault.contract.WatchLogs(opts, "SettleTransferEvent", fromRule, toRule, tokenRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(VaultSettleTransferEvent)
				if err := _Vault.contract.UnpackLog(event, "SettleTransferEvent", log); err != nil {
					// If the signature doesn't match, skip this log.
					if errors.Is(err, bind.ErrEventSignatureMismatch) {
						continue
					}
					return err
				}
				event.Raw = log

				select {
				case sink <- event:
				case err := <-sub.Err():
					return err
				case <-quit:
					return nil
				}
			case err := <-sub.Err():
				return err
			case <-quit:
				return nil
			}
		}
	}), nil
}

// ParseSettleTransferEvent is a log parse operation binding the contract event 0x64ad3e39d201e4130faf708e313a06db4dd40789aa747fc8f888a04f617ea6eb.
//
// Solidity: event SettleTransferEvent(address indexed from, address indexed to, address indexed token, uint256 amount, bytes32 settleId, bytes32 tradeId)
func (_Vault *VaultFilterer) ParseSettleTransferEvent(log types.Log) (*VaultSettleTransferEvent, error) {
	event := new(VaultSettleTransferEvent)
	if err := _Vault.contract.UnpackLog(event, "SettleTransferEvent", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// VaultWithdrawByAdminEventIterator is returned from FilterWithdrawByAdminEvent and is used to iterate over the raw logs and unpacked data for WithdrawByAdminEvent events raised by the Vault contract.
type VaultWithdrawByAdminEventIterator struct {
	Event *VaultWithdrawByAdminEvent // Event containing the contract specifics and raw log

	contract *bind.BoundContract // Generic contract to use for unpacking event data
	event    string              // Event name to use for unpacking event data

	logs chan types.Log        // Log channel receiving the found contract events
	sub  ethereum.Subscription // Subscription for errors, completion and termination
	done bool                  // Whether the subscription completed delivering logs
	fail error                 // Occurred error to stop iteration
}

// Next advances the iterator to the subsequent event, returning whether there
// are any more events found. In case of a retrieval or parsing error, false is
// returned and Error() can be queried for the exact failure.
func (it *VaultWithdrawByAdminEventIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(VaultWithdrawByAdminEvent)
			if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
				it.fail = err
				return false
			}
			it.Event.Raw = log
			return true

		default:
			return false
		}
	}
	// Iterator still in progress, wait for either a data or an error event
	select {
	case log := <-it.logs:
		it.Event = new(VaultWithdrawByAdminEvent)
		if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
			it.fail = err
			return false
		}
		it.Event.Raw = log
		return true

	case err := <-it.sub.Err():
		it.done = true
		it.fail = err
		return it.Next()
	}
}

// Error returns any retrieval or parsing error occurred during filtering.
func (it *VaultWithdrawByAdminEventIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *VaultWithdrawByAdminEventIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// VaultWithdrawByAdminEvent represents a WithdrawByAdminEvent event raised by the Vault contract.
type VaultWithdrawByAdminEvent struct {
	User       common.Address
	Token      common.Address
	Amount     *big.Int
	WithdrawId [32]byte
	Raw        types.Log // Blockchain specific contextual infos
}

// FilterWithdrawByAdminEvent is a free log retrieval operation binding the contract event 0x4043fc318301f1af9abf3192754a1bed0d0a51322e91c9d8a1af1281c237bddb.
//
// Solidity: event WithdrawByAdminEvent(address indexed user, address indexed token, uint256 amount, bytes32 indexed withdrawId)
func (_Vault *VaultFilterer) FilterWithdrawByAdminEvent(opts *bind.FilterOpts, user []common.Address, token []common.Address, withdrawId [][32]byte) (*VaultWithdrawByAdminEventIterator, error) {

	var userRule []interface{}
	for _, userItem := range user {
		userRule = append(userRule, userItem)
	}
	var tokenRule []interface{}
	for _, tokenItem := range token {
		tokenRule = append(tokenRule, tokenItem)
	}

	var withdrawIdRule []interface{}
	for _, withdrawIdItem := range withdrawId {
		withdrawIdRule = append(withdrawIdRule, withdrawIdItem)
	}

	logs, sub, err := _Vault.contract.FilterLogs(opts, "WithdrawByAdminEvent", userRule, tokenRule, withdrawIdRule)
	if err != nil {
		return nil, err
	}
	return &VaultWithdrawByAdminEventIterator{contract: _Vault.contract, event: "WithdrawByAdminEvent", logs: logs, sub: sub}, nil
}

// WatchWithdrawByAdminEvent is a free log subscription operation binding the contract event 0x4043fc318301f1af9abf3192754a1bed0d0a51322e91c9d8a1af1281c237bddb.
//
// Solidity: event WithdrawByAdminEvent(address indexed user, address indexed token, uint256 amount, bytes32 indexed withdrawId)
func (_Vault *VaultFilterer) WatchWithdrawByAdminEvent(opts *bind.WatchOpts, sink chan<- *VaultWithdrawByAdminEvent, user []common.Address, token []common.Address, withdrawId [][32]byte) (event.Subscription, error) {

	var userRule []interface{}
	for _, userItem := range user {
		userRule = append(userRule, userItem)
	}
	var tokenRule []interface{}
	for _, tokenItem := range token {
		tokenRule = append(tokenRule, tokenItem)
	}

	var withdrawIdRule []interface{}
	for _, withdrawIdItem := range withdrawId {
		withdrawIdRule = append(withdrawIdRule, withdrawIdItem)
	}

	logs, sub, err := _Vault.contract.WatchLogs(opts, "WithdrawByAdminEvent", userRule, tokenRule, withdrawIdRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(VaultWithdrawByAdminEvent)
				if err := _Vault.contract.UnpackLog(event, "WithdrawByAdminEvent", log); err != nil {
					// If the signature doesn't match, skip this log.
					if errors.Is(err, bind.ErrEventSignatureMismatch) {
						continue
					}
					return err
				}
				event.Raw = log

				select {
				case sink <- event:
				case err := <-sub.Err():
					return err
				case <-quit:
					return nil
				}
			case err := <-sub.Err():
				return err
			case <-quit:
				return nil
			}
		}
	}), nil
}

// ParseWithdrawByAdminEvent is a log parse operation binding the contract event 0x4043fc318301f1af9abf3192754a1bed0d0a51322e91c9d8a1af1281c237bddb.
//
// Solidity: event WithdrawByAdminEvent(address indexed user, address indexed token, uint256 amount, bytes32 indexed withdrawId)
func (_Vault *VaultFilterer) ParseWithdrawByAdminEvent(log types.Log) (*VaultWithdrawByAdminEvent, error) {
	event := new(VaultWithdrawByAdminEvent)
	if err := _Vault.contract.UnpackLog(event, "WithdrawByAdminEvent", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}
